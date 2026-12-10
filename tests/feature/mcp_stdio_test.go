package feature_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/actions"
	"app/bootstrap"
	"app/models"
)

// buildApp builds the application, as `laravel build` would, to run it as a real process.
func buildApp(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "app")
	cmd := osexec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = filepath.Join("..", "..")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	return bin
}

// stdioEnv is a migrated SQLite file that the test and an `app mcp` process share.
type stdioEnv struct {
	bin     string
	ctx     context.Context
	dbURL   string
	project models.Project
	editor  models.User
	owner   models.User
}

func newStdioEnv(t *testing.T) stdioEnv {
	t.Helper()
	dbURL := "sqlite:" + filepath.Join(t.TempDir(), "atlas.sqlite")
	for key, value := range stdioVars(dbURL) {
		t.Setenv(key, value)
	}
	app, err := laravel.New(bootstrap.Options())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	var out, errs bytes.Buffer
	if err := app.Call(t.Context(), console.New(nil, &out, &errs), "migrate", "--force"); err != nil {
		t.Fatalf("migrate: %v\n%s%s", err, out.String(), errs.String())
	}

	env := stdioEnv{bin: buildApp(t), ctx: app.Context(t.Context()), dbURL: dbURL}
	env.owner = models.User{Name: "Olive Owner", Email: "owner@example.com", SystemRole: models.RoleMember, Status: models.StatusActive}
	env.editor = models.User{Name: "Eddie Editor", Email: "editor@example.com", SystemRole: models.RoleMember, Status: models.StatusActive}
	for _, user := range []*models.User{&env.owner, &env.editor} {
		if err := model.Create(env.ctx, user); err != nil {
			t.Fatal(err)
		}
	}
	if env.project, err = actions.CreateProject(env.ctx, &env.owner, actions.ProjectInput{Name: "Stdio Atlas"}); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.AddProjectMember(env.ctx, &env.owner, &env.project, actions.MemberInput{Email: env.editor.Email, Role: models.ProjectEditor}); err != nil {
		t.Fatal(err)
	}

	return env
}

func stdioVars(dbURL string) map[string]string {
	return map[string]string{
		"APP_ENV": "testing", "APP_DEBUG": "true", "DATABASE_URL": dbURL, "OTEL_SDK_DISABLED": "true",
		"CACHE_STORE": "memory", "SESSION_DRIVER": "memory", "QUEUE_CONNECTION": "sync",
		"BROADCAST_CONNECTION": "discard", "FEATURE_STORE": "memory", "WORKFLOW_STORE": "memory",
		"LOG_CHANNEL": "stderr", "LOG_LEVEL": "error",
	}
}

func (env stdioEnv) token(t *testing.T, user *models.User, name string) (string, models.PersonalAccessToken) {
	t.Helper()
	issued, err := actions.CreatePAT(env.ctx, user, actions.PATInput{Name: name, Scopes: allScopes})
	if err != nil {
		t.Fatal(err)
	}

	return issued.Plaintext, issued.Token
}

// command runs `app mcp` with logging sent to stdout, the worst case for protocol hygiene.
func (env stdioEnv) command(t *testing.T, token string) *osexec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	t.Cleanup(cancel)
	cmd := osexec.CommandContext(ctx, env.bin, "mcp", "--token-env", "CONTEXT_ATLAS_TOKEN")
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "CONTEXT_ATLAS_TOKEN=" + token}
	for key, value := range stdioVars(env.dbURL) {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	cmd.Env = append(cmd.Env, "LOG_CHANNEL=stdout", "LOG_LEVEL=debug")

	return cmd
}

// rpcPeer speaks newline-delimited JSON-RPC to a child process and keeps every byte it printed.
type rpcPeer struct {
	t      *testing.T
	cmd    *osexec.Cmd
	stdin  io.WriteCloser
	lines  *bufio.Scanner
	stdout bytes.Buffer
	stderr bytes.Buffer
	nextID int
}

func startPeer(t *testing.T, cmd *osexec.Cmd) *rpcPeer {
	t.Helper()
	p := &rpcPeer{t: t, cmd: cmd}
	cmd.Stderr = &p.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p.stdin = stdin
	p.lines = bufio.NewScanner(io.TeeReader(stdout, &p.stdout))
	p.lines.Buffer(make([]byte, 0, 1<<20), 16<<20)

	p.request("initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "stdio-test", "version": "1.0.0"},
	})
	p.send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})

	return p
}

func (p *rpcPeer) send(message map[string]any) {
	p.t.Helper()
	line, err := json.Marshal(message)
	if err != nil {
		p.t.Fatal(err)
	}
	if _, err := p.stdin.Write(append(line, '\n')); err != nil {
		p.t.Fatalf("write: %v (stderr: %s)", err, p.stderr.String())
	}
}

// request returns the response to one request. Every line read on the way must be JSON-RPC.
func (p *rpcPeer) request(method string, params any) map[string]any {
	p.t.Helper()
	p.nextID++
	p.send(map[string]any{"jsonrpc": "2.0", "id": p.nextID, "method": method, "params": params})
	for p.lines.Scan() {
		var message map[string]any
		if err := json.Unmarshal(p.lines.Bytes(), &message); err != nil || message["jsonrpc"] != "2.0" {
			p.t.Fatalf("stdout carried a non JSON-RPC line: %q", p.lines.Text())
		}
		if id, ok := message["id"].(float64); ok && int(id) == p.nextID {
			return message
		}
	}
	p.t.Fatalf("the server closed stdout: %v (stderr: %s)", p.lines.Err(), p.stderr.String())

	return nil
}

// tool calls a tool and returns its structured result, its tool error text, or its protocol error.
func (p *rpcPeer) tool(name string, args map[string]any) (map[string]any, string, map[string]any) {
	p.t.Helper()
	response := p.request("tools/call", map[string]any{"name": name, "arguments": args})
	if rpcErr, ok := response["error"].(map[string]any); ok {
		return nil, "", rpcErr
	}
	result := response["result"].(map[string]any)
	text := path(result["content"].([]any)[0], "text").(string)
	if result["isError"] == true {
		return nil, text, nil
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		p.t.Fatal(err)
	}

	return out, "", nil
}

// close hangs up and checks that stdout carried nothing but JSON-RPC, even while logging went on.
func (p *rpcPeer) close() {
	p.t.Helper()
	_ = p.stdin.Close()
	for p.lines.Scan() {
		var message map[string]any
		if err := json.Unmarshal(p.lines.Bytes(), &message); err != nil || message["jsonrpc"] != "2.0" {
			p.t.Fatalf("stdout carried a non JSON-RPC line: %q", p.lines.Text())
		}
	}
	_ = p.cmd.Wait()
	for _, line := range strings.Split(strings.TrimSpace(p.stdout.String()), "\n") {
		if !strings.HasPrefix(line, `{"jsonrpc":"2.0"`) {
			p.t.Fatalf("stdout carried %q", line)
		}
	}
	if !strings.Contains(p.stderr.String(), "msg=query") {
		p.t.Fatalf("the stdout log channel did not end up on stderr: %q", p.stderr.String())
	}
}

func TestTheStdioServerRefusesABadTokenWithoutTouchingStdout(t *testing.T) {
	env := newStdioEnv(t)
	revokedRaw, revoked := env.token(t, &env.editor, "revoked")
	if err := actions.RevokePAT(env.ctx, &env.editor, &revoked); err != nil {
		t.Fatal(err)
	}

	for name, token := range map[string]string{
		"missing": "", "malformed": "not-a-token", "unknown": "ctxm_00000000_00000000000000000000000000000000", "revoked": revokedRaw,
	} {
		cmd := env.command(t, token)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err == nil {
			t.Fatalf("%s token: the server started", name)
		}
		if stdout.Len() != 0 {
			t.Fatalf("%s token: stdout carried %q", name, stdout.String())
		}
		if !strings.Contains(stderr.String(), "mcp:") {
			t.Fatalf("%s token: stderr = %q", name, stderr.String())
		}
	}
}

func TestTheStdioServerReverifiesTheTokenOnEveryCall(t *testing.T) {
	env := newStdioEnv(t)
	raw, pat := env.token(t, &env.editor, "local-agent")
	peer := startPeer(t, env.command(t, raw))

	projects, failure, rpcErr := peer.tool("context_list_projects", nil)
	if failure != "" || rpcErr != nil || len(projects["projects"].([]any)) != 1 {
		t.Fatalf("list = %v %q %v", projects, failure, rpcErr)
	}
	doc, failure, _ := peer.tool("context_upsert_document", upsertArgs(env.project.Slug, "stdio-doc", nil))
	if failure != "" || path(doc, "document", "updatedByName") != env.editor.Name+" (via local-agent)" {
		t.Fatalf("upsert = %v %q", doc, failure)
	}

	// Removing the owner from the project blocks the next call of the same session.
	members, err := model.Query[models.ProjectMember]().Where("user_id", "=", env.editor.ID).Get(env.ctx)
	if err != nil || len(members) != 1 {
		t.Fatal(err)
	}
	if err := actions.RemoveProjectMember(env.ctx, &env.owner, &env.project, &members[0]); err != nil {
		t.Fatal(err)
	}
	if _, failure, _ := peer.tool("context_get_atlas", map[string]any{"project": env.project.Slug}); !strings.Contains(failure, "404") {
		t.Fatalf("a removed member still read the atlas: %q", failure)
	}

	// Revoking the token rejects the very next call.
	if err := actions.RevokePAT(env.ctx, &env.editor, &pat); err != nil {
		t.Fatal(err)
	}
	if _, _, rpcErr := peer.tool("context_list_projects", nil); rpcErr == nil {
		t.Fatal("a revoked token kept working mid-session")
	}
	peer.close()

	// So does suspending its owner.
	raw, _ = env.token(t, &env.owner, "owner-agent")
	peer = startPeer(t, env.command(t, raw))
	if _, failure, rpcErr := peer.tool("context_list_projects", nil); failure != "" || rpcErr != nil {
		t.Fatalf("list = %q %v", failure, rpcErr)
	}
	if _, err := db.Exec(env.ctx, "update users set status = ?, suspended_at = ? where id = ?", models.StatusSuspended, time.Now().UTC(), env.owner.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, rpcErr := peer.tool("context_list_projects", nil); rpcErr == nil {
		t.Fatal("a suspended owner's token kept working mid-session")
	}
	peer.close()
}
