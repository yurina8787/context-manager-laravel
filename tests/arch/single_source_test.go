package arch_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"testing"
)

// appGoFiles lists the application's non-test Go files outside the given top-level directories.
func appGoFiles(t *testing.T, root string, skip ...string) []string {
	t.Helper()

	skipped := map[string]bool{"node_modules": true, "tests": true, "database": true}
	for _, dir := range skip {
		skipped[dir] = true
	}

	var files []string
	for _, dir := range []string{"actions", "authguard", "bootstrap", "commands", "handlers", "jobs", "listeners", "mcpserver", "models", "policies", "routes", "services"} {
		if skipped[dir] {
			continue
		}
		files = append(files, walkGoFiles(t, filepath.Join(root, dir))...)
	}

	return files
}

func parseGo(t *testing.T, fset *token.FileSet, path string) *ast.File {
	t.Helper()

	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}

	return file
}

func isStringLit(expr ast.Expr, want string) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	value, err := strconv.Unquote(lit.Value)

	return err == nil && value == want
}

func isSelectorNamed(expr ast.Expr, name string) bool {
	sel, ok := expr.(*ast.SelectorExpr)

	return ok && sel.Sel.Name == name
}

func isNil(expr ast.Expr) bool {
	ident, ok := expr.(*ast.Ident)

	return ok && ident.Name == "nil"
}

// "Active user" (status active and not suspended) was copied into 14 places across five
// feature commits. models.ActiveUsers and User.IsActive are now its only definition.
func TestActiveUserRuleLivesOnlyInModels(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()

	for _, path := range appGoFiles(t, root, "models") {
		rel := relPath(t, root, path)
		ast.Inspect(parseGo(t, fset, path), func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.CallExpr:
				if isSelectorNamed(node.Fun, "WhereNull") && len(node.Args) == 1 && isStringLit(node.Args[0], "suspended_at") {
					t.Errorf("%s:%d: filtering on suspended_at re-implements the active-user rule; start from models.ActiveUsers()", rel, fset.Position(node.Pos()).Line)
				}
				if isSelectorNamed(node.Fun, "Where") && len(node.Args) == 3 && isStringLit(node.Args[0], "status") && isSelectorNamed(node.Args[2], "StatusActive") {
					t.Errorf("%s:%d: filtering on status = active re-implements the active-user rule; start from models.ActiveUsers()", rel, fset.Position(node.Pos()).Line)
				}
			case *ast.BinaryExpr:
				if (node.Op == token.EQL || node.Op == token.NEQ) &&
					(isSelectorNamed(node.X, "SuspendedAt") && isNil(node.Y) || isSelectorNamed(node.Y, "SuspendedAt") && isNil(node.X)) {
					t.Errorf("%s:%d: comparing SuspendedAt with nil re-implements the active-user rule; call User.IsActive()", rel, fset.Position(node.Pos()).Line)
				}
			}

			return true
		})
	}
}

// The evidence cap was once written as a Rejection in the REST handler only, so the web app and
// MCP never applied it. A refusal a handler builds itself covers one entry point; put the rule in
// the action every entry point calls.
func TestHandlersDoNotBuildRejections(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()

	for _, path := range walkGoFiles(t, filepath.Join(root, "handlers")) {
		rel := relPath(t, root, path)
		ast.Inspect(parseGo(t, fset, path), func(n ast.Node) bool {
			if lit, ok := n.(*ast.CompositeLit); ok && isSelectorNamed(lit.Type, "Rejection") {
				t.Errorf("%s:%d: handlers must not build actions.Rejection; enforce the rule inside the action so web, REST and MCP all apply it", rel, fset.Position(lit.Pos()).Line)
			}

			return true
		})
	}
}
