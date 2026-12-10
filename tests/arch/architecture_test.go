package arch_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"app/internal/atlas"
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

// publicRoutes are the only routes reachable without a session or a token. Every path is
// listed explicitly so no new endpoint can slip under a wildcard.
var publicRoutes = map[string][]string{
	"routes/web.go": {
		"/", "/login", "/register", "/recover",
		"/passkeys/login/challenge", "/passkeys/login/verify",
		"/passkeys/register/challenge", "/passkeys/register/verify",
		"/passkeys/recover/challenge", "/passkeys/recover/verify",
	},
	"routes/api.go": {"/version"},
}

var routeRegistrars = map[string]bool{
	"Get": true, "Post": true, "Put": true, "Patch": true, "Delete": true, "Options": true,
	"Any": true, "Match": true, "Handle": true,
	"Resource": true, "Singleton": true, "View": true, "Inertia": true,
	"Redirect": true, "PermanentRedirect": true, "Static": true,
}

type registeredRoute struct {
	path    string
	guarded bool
	line    int
}

func TestProtectedRoutesRequireAuthMiddleware(t *testing.T) {
	root := repoRoot(t)
	mustSee := map[string][]string{
		"routes/web.go": {"/projects/{project}/focus-events", "/projects/{project}/tasks/{task}/position", "/projects/{project}/github-config", "/projects/{project}/github-sync", "/settings/tokens/{token}", "/admin/users", "/admin/projects", "/admin/projects/{project}/git-sync"},
		"routes/api.go": {"/mcp", "/v1/projects", "/v1/projects/{project}/atlas", "/v1/projects/{project}/documents/{slug}"},
	}

	for file, public := range publicRoutes {
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, filepath.Join(root, file), nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}

		var routes []registeredRoute
		for _, decl := range parsed.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil && fn.Recv == nil {
				routes = append(routes, collectRoutes(t, fset, fn.Body, false, "")...)
			}
		}

		seen := map[string]bool{}
		for _, route := range routes {
			seen[route.path] = route.guarded
			if !route.guarded && !isPublicRoute(route.path, public) {
				t.Errorf("%s:%d: route %q is outside every auth.Authenticate{} and auth.Via(...) group", file, route.line, route.path)
			}
		}
		for _, path := range mustSee[file] {
			if guarded, ok := seen[path]; !ok || !guarded {
				t.Errorf("%s: expected guarded route %q (found=%v guarded=%v)", file, path, ok, guarded)
			}
		}
	}
}

// collectRoutes walks a routes function, following Group callbacks and the middleware and
// prefixes chained before each registration.
func collectRoutes(t *testing.T, fset *token.FileSet, body *ast.BlockStmt, guarded bool, prefix string) []registeredRoute {
	t.Helper()

	var routes []registeredRoute
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		switch {
		case sel.Sel.Name == "Group" && len(call.Args) == 1:
			fn, ok := call.Args[0].(*ast.FuncLit)
			if !ok {
				t.Fatalf("%s: Group needs an inline func", fset.Position(call.Pos()))
			}
			chainGuarded, chainUnprotected, chainPrefix := routeChain(sel.X)
			nextGuarded := (guarded && !chainUnprotected) || chainGuarded
			routes = append(routes, collectRoutes(t, fset, fn.Body, nextGuarded, prefix+chainPrefix)...)

			return false

		case routeRegistrars[sel.Sel.Name]:
			arg := 0
			if sel.Sel.Name == "Match" {
				arg = 1
			}
			if len(call.Args) <= arg {
				return true
			}
			lit, ok := call.Args[arg].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				t.Errorf("%s: route paths must be string literals", fset.Position(call.Pos()))

				return false
			}
			path, _ := strconv.Unquote(lit.Value)
			if sel.Sel.Name == "Handle" {
				if _, uri, ok := strings.Cut(path, " "); ok {
					path = strings.TrimSpace(uri)
				}
			}
			chainGuarded, chainUnprotected, chainPrefix := routeChain(sel.X)
			routes = append(routes, registeredRoute{
				path: prefix + chainPrefix + path, guarded: (guarded && !chainUnprotected) || chainGuarded, line: fset.Position(call.Pos()).Line,
			})

			return false
		}

		return true
	})

	return routes
}

// routeChain reads route.Prefix(...).Middleware(...).Without(...) style receivers.
func routeChain(expr ast.Expr) (guarded, unprotected bool, prefix string) {
	for {
		call, ok := expr.(*ast.CallExpr)
		if !ok {
			return guarded, unprotected, prefix
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return guarded, unprotected, prefix
		}
		switch sel.Sel.Name {
		case "Middleware":
			for _, arg := range call.Args {
				guarded = guarded || isAuthMiddleware(arg)
			}
		case "Without":
			for _, arg := range call.Args {
				if isAuthMiddleware(arg) {
					unprotected = true
				}
			}
		case "Prefix":
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				value, _ := strconv.Unquote(lit.Value)
				prefix = value + prefix
			}
		}
		expr = sel.X
	}
}

func isAuthMiddleware(expr ast.Expr) bool {
	switch e := expr.(type) {
	case *ast.CompositeLit:
		return isAuthSelector(e.Type, "Authenticate")
	case *ast.CallExpr:
		fun := e.Fun
		if index, ok := fun.(*ast.IndexExpr); ok {
			fun = index.X
		}

		return isAuthSelector(fun, "Via")
	}

	return false
}

func isAuthSelector(expr ast.Expr, name string) bool {
	if index, ok := expr.(*ast.IndexExpr); ok {
		expr = index.X
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)

	return ok && pkg.Name == "auth"
}

func isPublicRoute(path string, public []string) bool {
	for _, allowed := range public {
		if base, ok := strings.CutSuffix(allowed, "/*"); ok && strings.HasPrefix(path, base+"/") || path == allowed {
			return true
		}
	}

	return false
}

func TestAtlasSnapshotJSONContractMatchesSchema(t *testing.T) {
	root := repoRoot(t)
	dir := filepath.Join(root, "internal", "atlas", "testdata", "corpus")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var raws []atlas.RawDocument
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		raws = append(raws, atlas.RawDocument{Filename: entry.Name(), Content: string(content)})
	}
	snapshot := atlas.BuildAtlas(raws).Snapshot(atlas.ProjectSummary{ID: 7, Slug: "context-atlas", Name: "Context Atlas"}, "2026-12-10T00:00:00Z")

	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(encoded, &doc); err != nil {
		t.Fatal(err)
	}

	c := contract{t: t}
	c.keys("$", doc, "project", "documents", "atlas", "warnings", "generatedAt")
	c.array("$.documents", doc["documents"])
	c.str("$.generatedAt", doc["generatedAt"])

	project := c.object("$.project", doc["project"])
	c.keys("$.project", project, "id", "slug", "name")
	if id, ok := project["id"].(float64); !ok || id != float64(int64(id)) {
		t.Errorf("$.project.id = %v, want an integer", project["id"])
	}
	if slug := c.str("$.project.slug", project["slug"]); !regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`).MatchString(slug) {
		t.Errorf("$.project.slug = %q does not match the slug pattern", slug)
	}
	c.str("$.project.name", project["name"])

	graph := c.object("$.atlas", doc["atlas"])
	c.keys("$.atlas", graph, "entities", "edges", "layers", "backlinksByDoc", "connectedDocIds", "diagnostics", "canvas")
	c.array("$.atlas.entities", graph["entities"])
	c.object("$.atlas.backlinksByDoc", graph["backlinksByDoc"])
	c.object("$.atlas.connectedDocIds", graph["connectedDocIds"])
	c.object("$.atlas.canvas", graph["canvas"])
	edges := c.array("$.atlas.edges", graph["edges"])
	if len(edges) == 0 {
		t.Fatal("the corpus produced no edges, so the edge contract went unchecked")
	}
	for i, edge := range edges {
		c.edge(fmt.Sprintf("$.atlas.edges[%d]", i), edge)
	}
	for i, diagnostic := range c.array("$.atlas.diagnostics", graph["diagnostics"]) {
		c.diagnostic(fmt.Sprintf("$.atlas.diagnostics[%d]", i), diagnostic)
	}
	for i, warning := range c.array("$.warnings", doc["warnings"]) {
		c.diagnostic(fmt.Sprintf("$.warnings[%d]", i), warning)
	}

	layers := c.object("$.atlas.layers", graph["layers"])
	c.keys("$.atlas.layers", layers, "data", "system")
	for _, name := range []string{"data", "system"} {
		at := "$.atlas.layers." + name
		layer := c.object(at, layers[name])
		c.keys(at, layer, "layer", "entities", "edges", "canvas")
		if layer["layer"] != name {
			t.Errorf("%s.layer = %v, want %q", at, layer["layer"], name)
		}
		if len(c.array(at+".entities", layer["entities"])) == 0 {
			t.Errorf("%s.entities is empty, so the layer contract went unchecked", at)
		}
		for i, edge := range c.array(at+".edges", layer["edges"]) {
			c.edge(fmt.Sprintf("%s.edges[%d]", at, i), edge)
		}
		canvas := c.object(at+".canvas", layer["canvas"])
		c.keys(at+".canvas", canvas, "width", "height")
		if width, _ := canvas["width"].(float64); width < 680 {
			t.Errorf("%s.canvas.width = %v, want >= 680", at, canvas["width"])
		}
		if height, _ := canvas["height"].(float64); height < 400 {
			t.Errorf("%s.canvas.height = %v, want >= 400", at, canvas["height"])
		}
	}
}

// contract checks decoded JSON against the Section 5.1 schema of docs/design-blueprint.md.
type contract struct{ t *testing.T }

func (c contract) keys(at string, obj map[string]any, keys ...string) {
	c.t.Helper()
	for _, key := range keys {
		if _, ok := obj[key]; !ok {
			c.t.Errorf("%s is missing required key %q", at, key)
		}
	}
}

func (c contract) object(at string, value any) map[string]any {
	c.t.Helper()
	obj, ok := value.(map[string]any)
	if !ok {
		c.t.Errorf("%s = %v, want an object", at, value)
	}

	return obj
}

func (c contract) array(at string, value any) []any {
	c.t.Helper()
	items, ok := value.([]any)
	if !ok {
		c.t.Errorf("%s = %v, want an array (never null)", at, value)
	}

	return items
}

func (c contract) str(at string, value any) string {
	c.t.Helper()
	s, ok := value.(string)
	if !ok {
		c.t.Errorf("%s = %v, want a string", at, value)
	}

	return s
}

func (c contract) boolean(at string, value any) {
	c.t.Helper()
	if _, ok := value.(bool); !ok {
		c.t.Errorf("%s = %v, want a boolean", at, value)
	}
}

func (c contract) oneOf(at string, value any, allowed ...string) {
	c.t.Helper()
	s := c.str(at, value)
	for _, a := range allowed {
		if s == a {
			return
		}
	}
	c.t.Errorf("%s = %q, want one of %v", at, s, allowed)
}

func (c contract) edge(at string, value any) {
	c.t.Helper()
	edge := c.object(at, value)
	c.keys(at, edge, "id", "from", "to", "label", "broken", "crossLayer", "fromDocId")
	for _, key := range []string{"id", "from", "to", "label", "fromDocId"} {
		c.str(at+"."+key, edge[key])
	}
	c.boolean(at+".broken", edge["broken"])
	c.boolean(at+".crossLayer", edge["crossLayer"])
	for _, key := range []string{"cardinality", "toDocId"} {
		if v, ok := edge[key]; ok {
			c.str(at+"."+key, v)
		}
	}
	for _, key := range []string{"fromLayer", "toLayer"} {
		if v, ok := edge[key]; ok {
			c.oneOf(at+"."+key, v, "data", "system")
		}
	}
}

func (c contract) diagnostic(at string, value any) {
	c.t.Helper()
	diagnostic := c.object(at, value)
	c.keys(at, diagnostic, "kind", "severity", "message")
	c.oneOf(at+".kind", diagnostic["kind"], "orphan_document", "broken_wiki_link", "broken_relation", "invalid_filename", "invalid_document")
	c.oneOf(at+".severity", diagnostic["severity"], "warning", "error")
	c.str(at+".message", diagnostic["message"])
	for _, key := range []string{"docId", "target"} {
		if v, ok := diagnostic[key]; ok {
			c.str(at+"."+key, v)
		}
	}
}
