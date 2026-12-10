package arch_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

var allowedCRUDVerbs = map[string]bool{
	"Index":   true,
	"Create":  true,
	"Store":   true,
	"Show":    true,
	"Edit":    true,
	"Update":  true,
	"Destroy": true,
}

// Explicit allowlist for non-CRUD exported handler functions.
var allowedHandlerExceptions = map[string]map[string]bool{
	"handlers/mcp": {
		"Handler": true,
	},
}

var roleStringLiterals = map[string]bool{
	"admin":  true,
	"member": true,
	"owner":  true,
	"editor": true,
	"viewer": true,
}

var roleFieldNames = map[string]bool{
	"SystemRole":  true,
	"Role":        true,
	"ProjectRole": true,
}

func TestHandlersExportOnlyCRUDVerbs(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, filepath.Join(root, "handlers"))

	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		relFile := relPath(t, root, path)
		relDir := filepath.ToSlash(filepath.Dir(relFile))

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !ast.IsExported(fn.Name.Name) {
				continue
			}

			if allowedCRUDVerbs[fn.Name.Name] {
				continue
			}
			if allowedHandlerExceptions[relDir][fn.Name.Name] {
				continue
			}

			pos := fset.Position(fn.Pos())
			t.Errorf(
				"%s:%d: handler package %q exports %q; only CRUD verbs (Index, Create, Store, Show, Edit, Update, Destroy) are allowed",
				relFile, pos.Line, relDir, fn.Name.Name,
			)
		}
	}
}

func TestHandlersDoNotCheckUserRolesDirectly(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, filepath.Join(root, "handlers"))

	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		relFile := relPath(t, root, path)

		ast.Inspect(file, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.BinaryExpr:
				if node.Op != token.EQL && node.Op != token.NEQ {
					return true
				}
				if (isRoleSelector(node.X) && isRoleValueExpr(node.Y)) ||
					(isRoleSelector(node.Y) && isRoleValueExpr(node.X)) ||
					isSystemRoleSelector(node.X) || isSystemRoleSelector(node.Y) {
					pos := fset.Position(node.Pos())
					t.Errorf(
						"%s:%d: direct role comparison in handler is forbidden; delegate authorization to policies/",
						relFile, pos.Line,
					)
				}

			case *ast.SwitchStmt:
				if node.Tag == nil || !isRoleSelector(node.Tag) {
					return true
				}
				if isSystemRoleSelector(node.Tag) {
					pos := fset.Position(node.Tag.Pos())
					t.Errorf(
						"%s:%d: switching on .SystemRole in handler is forbidden; delegate authorization to policies/",
						relFile, pos.Line,
					)
					return true
				}
				for _, stmt := range node.Body.List {
					cc, ok := stmt.(*ast.CaseClause)
					if !ok {
						continue
					}
					for _, expr := range cc.List {
						if isRoleValueExpr(expr) {
							pos := fset.Position(expr.Pos())
							t.Errorf(
								"%s:%d: switching on user role in handler is forbidden; delegate authorization to policies/",
								relFile, pos.Line,
							)
						}
					}
				}
			}
			return true
		})
	}
}

func TestInternalAtlasPureImports(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, filepath.Join(root, "internal", "atlas"))

	forbidden := []string{
		"go.laravel.com",
		"database/sql",
		"io/ioutil",
		"net",
		"net/http",
		"os",
		"syscall",
	}

	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		relFile := relPath(t, root, path)
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", relFile, err)
			}

			pos := fset.Position(spec.Pos())
			if isForbiddenAppImportInAtlas(imp) {
				t.Errorf(
					"%s:%d: internal/atlas must not import %q (keep internal/atlas pure with zero app/framework/IO dependencies)",
					relFile, pos.Line, imp,
				)
				continue
			}

			for _, prefix := range forbidden {
				if matchesPkgPrefix(imp, prefix) {
					t.Errorf(
						"%s:%d: internal/atlas must not import %q (forbidden prefix %q)",
						relFile, pos.Line, imp, prefix,
					)
					break
				}
			}
		}
	}
}

func TestPoliciesDependencyIsolation(t *testing.T) {
	root := repoRoot(t)
	files := walkGoFiles(t, filepath.Join(root, "policies"))

	forbidden := []string{
		"app/handlers",
		"app/actions",
		"app/commands",
		"app/mcpserver",
		"app/routes",
		"app/bootstrap",
	}

	fset := token.NewFileSet()
	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}

		relFile := relPath(t, root, path)
		for _, spec := range file.Imports {
			imp, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatalf("unquote import in %s: %v", relFile, err)
			}

			pos := fset.Position(spec.Pos())
			for _, prefix := range forbidden {
				if matchesPkgPrefix(imp, prefix) {
					t.Errorf(
						"%s:%d: policies must not import %q (forbidden prefix %q)",
						relFile, pos.Line, imp, prefix,
					)
					break
				}
			}
		}
	}
}

func TestNoUnsafeDangerousHTMLInFrontend(t *testing.T) {
	root := repoRoot(t)
	files := walkFrontendFiles(t, filepath.Join(root, "resources", "js"))

	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		relFile := relPath(t, root, path)
		stripped := stripJSComments(string(content))
		for i, line := range strings.Split(stripped, "\n") {
			if strings.Contains(line, "dangerouslySetInnerHTML") {
				t.Errorf(
					"%s:%d: dangerouslySetInnerHTML is forbidden; render untrusted HTML inside the sandboxed iframe component",
					relFile, i+1,
				)
			}
		}
	}
}

func TestIframeSandboxNeverAllowsSameOrigin(t *testing.T) {
	root := repoRoot(t)
	files := walkFrontendFiles(t, filepath.Join(root, "resources", "js"))

	disallowedSandboxTokens := []string{
		"allow-same-origin",
		"allow-forms",
		"allow-popups",
		"allow-top-navigation",
		"allow-modals",
		"allow-downloads",
	}

	for _, path := range files {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}

		relFile := relPath(t, root, path)
		stripped := stripJSComments(string(content))
		for i, line := range strings.Split(stripped, "\n") {
			lower := strings.ToLower(line)
			for _, tok := range disallowedSandboxTokens {
				if strings.Contains(lower, tok) {
					t.Errorf(
						"%s:%d: iframe sandbox must only use allow-scripts; forbidden token %q found",
						relFile, i+1, tok,
					)
				}
			}
		}
	}
}

func repoRoot(t *testing.T) string {
	t.Helper()

	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("could not locate go.mod from working directory")
		}
		dir = parent
	}
}

func relPath(t *testing.T, root, path string) string {
	t.Helper()

	rel, err := filepath.Rel(root, path)
	if err != nil {
		t.Fatalf("rel path for %s: %v", path, err)
	}
	return filepath.ToSlash(rel)
}

func walkGoFiles(t *testing.T, dir string) []string {
	t.Helper()

	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		t.Fatalf("stat %s: %v", dir, err)
	}

	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		name := d.Name()
		if strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

func walkFrontendFiles(t *testing.T, dir string) []string {
	t.Helper()

	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		t.Fatalf("stat %s: %v", dir, err)
	}

	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		ext := filepath.Ext(d.Name())
		if ext == ".ts" || ext == ".tsx" || ext == ".js" || ext == ".jsx" {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return files
}

func isRoleSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && roleFieldNames[sel.Sel.Name]
}

func isSystemRoleSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "SystemRole"
}

func isRoleValueExpr(expr ast.Expr) bool {
	if isRoleStringLiteral(expr) {
		return true
	}
	switch v := expr.(type) {
	case *ast.Ident:
		return isRoleConstName(v.Name)
	case *ast.SelectorExpr:
		return isRoleConstName(v.Sel.Name)
	}
	return false
}

func isRoleConstName(name string) bool {
	return strings.HasPrefix(name, "Role") || strings.HasPrefix(name, "SystemRole") || strings.HasPrefix(name, "ProjectRole")
}

func isRoleStringLiteral(expr ast.Expr) bool {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	val, err := strconv.Unquote(lit.Value)
	if err != nil {
		return false
	}
	return roleStringLiterals[strings.ToLower(val)]
}

func isForbiddenAppImportInAtlas(imp string) bool {
	if imp == "app" {
		return true
	}
	if !strings.HasPrefix(imp, "app/") {
		return false
	}
	return !matchesPkgPrefix(imp, "app/internal/atlas")
}

func matchesPkgPrefix(imp, prefix string) bool {
	return imp == prefix || strings.HasPrefix(imp, prefix+"/")
}

// stripJSComments removes // and /* */ comments while preserving string/template
// literals and line numbers so reported line offsets stay exact.
func stripJSComments(src string) string {
	var b strings.Builder
	b.Grow(len(src))

	const (
		stateCode = iota
		stateSingleQuote
		stateDoubleQuote
		stateTemplate
		stateLineComment
		stateBlockComment
	)

	state := stateCode
	for i := 0; i < len(src); i++ {
		ch := src[i]
		var next byte
		if i+1 < len(src) {
			next = src[i+1]
		}

		switch state {
		case stateCode:
			switch {
			case ch == '/' && next == '/':
				state = stateLineComment
				i++
			case ch == '/' && next == '*':
				state = stateBlockComment
				i++
			case ch == '\'':
				state = stateSingleQuote
				b.WriteByte(ch)
			case ch == '"':
				state = stateDoubleQuote
				b.WriteByte(ch)
			case ch == '`':
				state = stateTemplate
				b.WriteByte(ch)
			default:
				b.WriteByte(ch)
			}

		case stateSingleQuote:
			b.WriteByte(ch)
			if ch == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if ch == '\'' {
				state = stateCode
			}

		case stateDoubleQuote:
			b.WriteByte(ch)
			if ch == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if ch == '"' {
				state = stateCode
			}

		case stateTemplate:
			b.WriteByte(ch)
			if ch == '\\' && i+1 < len(src) {
				i++
				b.WriteByte(src[i])
			} else if ch == '`' {
				state = stateCode
			}

		case stateLineComment:
			if ch == '\n' {
				b.WriteByte('\n')
				state = stateCode
			}

		case stateBlockComment:
			if ch == '*' && next == '/' {
				state = stateCode
				i++
			} else if ch == '\n' {
				b.WriteByte('\n')
			}
		}
	}

	return b.String()
}
