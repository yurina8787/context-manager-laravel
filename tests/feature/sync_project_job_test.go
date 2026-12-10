package feature_test

import (
	"os"
	osexec "os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/internal/atlas"
	"app/jobs"
	"app/models"
	"app/tests"
)

func (w *workspace) exportTo(t *testing.T, dir string) {
	t.Helper()
	if filepath.IsAbs(dir) {
		t.Setenv("GIT_EXPORT_ROOT", dir)
	}
	exec(t, w.client, "update projects set git_export_path = ? where id = ?", dir, w.project.ID)
	w.project.GitExportPath = &dir
}

func readExport(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(dir, "docs", "context"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(dir, "docs", "context", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		files[entry.Name()] = string(content)
	}

	return files
}

func TestRequestingASyncQueuesTheJobForEditorsAndUp(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	queued := queuetest.New(client)
	path := w.base() + "/sync"

	// Nothing is configured yet.
	w.as(&w.editor).PostJSON(path, nil).AssertUnprocessable()
	queued.AssertNothingPushed()

	w.exportTo(t, t.TempDir())
	w.as(&w.outsider).PostJSON(path, nil).AssertNotFound()
	w.as(&w.viewer).PostJSON(path, nil).AssertForbidden()
	queued.AssertNothingPushed()

	for _, user := range []*models.User{&w.editor, &w.owner, &w.admin} {
		w.as(user).PostJSON(path, nil).AssertAccepted()
	}
	queued.AssertPushedTimes[jobs.SyncProject](3)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncProject]) bool {
		return job.Job.ProjectID == w.project.ID && job.Job.ActorUserID == w.editor.ID
	})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.sync_requested"})
}

func TestTheSyncJobExportsFormalDocumentsOnly(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	w.exportTo(t, dir)
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))

	er := "```er\n" + `[{"name":"Order","kind":"table","fields":[{"name":"id","type":"int","key":"pk"}]},` +
		`{"name":"Checkout","kind":"service","relations":[{"to":"Order","label":"writes"}]}]` + "\n```\n"
	w.createDoc(t, "checkout-model", map[string]any{"body": er})
	w.createDoc(t, "checkout-mock", map[string]any{"category": "mockup", "format": "html", "body": "<!doctype html><h1>Mock</h1>"})
	doc := w.createDoc(t, "kept-note", nil)
	w.simulate(t, "secret-idea")
	w.comment(t, doc, &w.viewer, "A private thought")

	// Pre-existing user-authored markdown and non-markdown files must NEVER be deleted by export.
	if err := os.MkdirAll(filepath.Join(dir, "docs", "context"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"hand-authored.md", "keep-me.txt"} {
		if err := os.WriteFile(filepath.Join(dir, "docs", "context", name), []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID, ActorUserID: w.editor.ID}).AssertSucceeded()

	files := readExport(t, dir)
	for _, name := range []string{"checkout-model.md", "checkout-mock.md", "kept-note.md", "hand-authored.md", "keep-me.txt", ".context-atlas-export.json"} {
		if _, ok := files[name]; !ok {
			t.Errorf("missing %s in %v", name, files)
		}
	}
	if _, ok := files["secret-idea.md"]; ok || len(files) != 6 {
		t.Errorf("unexpected exported files: %v", files)
	}
	for name, content := range files {
		if strings.Contains(content, "A private thought") || strings.Contains(content, "A tentative idea") {
			t.Errorf("%s leaked a comment or simulation", name)
		}
	}

	mock := files["checkout-mock.md"]
	for _, want := range []string{"format: html", "evidence:", "createdBy: " + `"` + w.editor.Name + `"`, "updatedBy:", "createdAt: ", "updatedAt: ", "<h1>Mock</h1>"} {
		if !strings.Contains(mock, want) {
			t.Errorf("checkout-mock.md lacks %q:\n%s", want, mock)
		}
	}
	if !strings.Contains(files["checkout-model.md"], "format: markdown") {
		t.Errorf("checkout-model.md lacks format: markdown")
	}

	// Exported files read back through the atlas without a single warning.
	var raws []atlas.RawDocument
	for _, name := range []string{"checkout-model.md", "checkout-mock.md", "kept-note.md"} {
		raws = append(raws, atlas.RawDocument{Filename: name, Content: files[name]})
	}
	result := atlas.BuildAtlas(raws)
	if len(result.Warnings) != 0 || len(result.Documents) != 3 {
		t.Fatalf("round trip: %d documents, warnings %+v", len(result.Documents), result.Warnings)
	}
	if len(result.Atlas.Layers.Data.Entities) != 1 || len(result.Atlas.Layers.System.Entities) != 1 {
		t.Fatalf("round trip lost the ER layers: %+v", result.Atlas.Layers)
	}
	for _, doc := range result.Documents {
		if doc.CreatedByName != w.editor.Name || len(doc.Evidence) == 0 || doc.CreatedAt == "" || doc.UpdatedAt == "" {
			t.Errorf("%s lost its attribution: %+v", doc.ID, doc)
		}
	}

	synced, _ := db.SelectOne[models.Project](client.Context(), "select * from projects where id = ?", w.project.ID)
	if synced.LastSyncedAt == nil || !synced.LastSyncedAt.UTC().Equal(stampNow(client)) {
		t.Fatalf("last_synced_at = %v", synced.LastSyncedAt)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.synced", "target_id": itoa(w.project.ID)})

	// Deleting a previously exported document removes ONLY its manifest-tracked file on the next sync,
	// while keeping the hand-authored file intact.
	if err := actions.DeleteDocument(client.Context(), &w.editor, &w.project, &doc); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()
	afterDelete := readExport(t, dir)
	if _, ok := afterDelete["kept-note.md"]; ok {
		t.Error("a deleted manifest-tracked document was still exported")
	}
	if _, ok := afterDelete["hand-authored.md"]; !ok {
		t.Error("a pre-existing hand-authored markdown file was wrongly deleted")
	}

	// Another project cannot export into a directory already managed by this project.
	other := newWorkspace(t, client)
	other.createDoc(t, "other-doc", nil)
	if _, err := actions.ExportProjectToDirectory(client.Context(), &other.project, dir); webStatus(err) != 409 {
		t.Fatalf("cross-project export into same dir: err=%v, want 409", err)
	}
}

func TestTheExportPathIsValidated(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "checkout-flow", nil)
	base := t.TempDir()
	t.Setenv("GIT_EXPORT_ROOT", base)

	for _, dir := range []string{"", "relative/path", "../escape", base + "/../escape", "./docs"} {
		if _, err := actions.ExportProjectToDirectory(client.Context(), &w.project, dir); err == nil {
			t.Errorf("export to %q should be refused", dir)
		} else if webStatus(err) != 422 {
			t.Errorf("export to %q: status %d, want 422", dir, webStatus(err))
		}
	}
	if _, err := os.Stat(filepath.Join(base, "docs")); err == nil {
		t.Error("a refused export still wrote files")
	}

	// A bad stored path is recorded, not retried forever.
	w.exportTo(t, "relative/path")
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID, ActorUserID: w.editor.ID}).AssertSucceeded()
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.sync_failed"})
	w.as(&w.editor).PostJSON(w.base()+"/sync", nil).AssertUnprocessable()
}

func TestSyncCommitsToAGitRepositoryOnlyWhenSomethingChanged(t *testing.T) {
	if _, err := osexec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	if out, err := osexec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	w.exportTo(t, dir)
	doc := w.createDoc(t, "checkout-flow", nil)
	commits := func() string {
		out, _ := osexec.Command("git", "-C", dir, "rev-list", "--count", "HEAD").Output()

		return strings.TrimSpace(string(out))
	}

	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()
	if got := commits(); got != "1" {
		t.Fatalf("commits after first sync = %q", got)
	}
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()
	if got := commits(); got != "1" {
		t.Fatalf("an unchanged export made a commit: %q", got)
	}

	w.createDoc(t, "checkout-flow", map[string]any{"title": "Changed", "expectedUpdatedAt": doc.UpdatedAt.UTC()})
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()
	if got := commits(); got != "2" {
		t.Fatalf("commits after a change = %q", got)
	}
}

func TestSyncWorksWithoutGit(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	w.exportTo(t, dir)
	w.createDoc(t, "checkout-flow", nil)

	summary, err := actions.ExportProjectToDirectory(client.Context(), &w.project, dir)
	if err != nil || summary.Written != 1 || summary.Committed {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}
	if _, ok := readExport(t, dir)["checkout-flow.md"]; !ok {
		t.Fatal("document not exported")
	}
}

func TestSyncDoesNotCommitOnAnotherBranchThanConfigured(t *testing.T) {
	if _, err := osexec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	if out, err := osexec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	w.exportTo(t, dir)
	branch := "release"
	w.project.GitBranch = &branch
	w.createDoc(t, "checkout-flow", nil)

	summary, err := actions.ExportProjectToDirectory(client.Context(), &w.project, dir)
	if err != nil || summary.Committed || summary.GitNote == "" || summary.Written != 1 {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}
	if _, ok := readExport(t, dir)["checkout-flow.md"]; !ok {
		t.Fatal("the files should still be exported")
	}
}

func TestExportRefusesToOverwritePreExistingUnmanagedMarkdown(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	w.exportTo(t, dir)

	contextDir := filepath.Join(dir, "docs", "context")
	if err := os.MkdirAll(contextDir, 0o755); err != nil {
		t.Fatal(err)
	}
	handAuthored := "# Hand-authored spec\nDo not clobber me.\n"
	if err := os.WriteFile(filepath.Join(contextDir, "checkout-flow.md"), []byte(handAuthored), 0o644); err != nil {
		t.Fatal(err)
	}

	w.createDoc(t, "other-doc", nil)
	w.createDoc(t, "checkout-flow", nil)

	if _, err := actions.ExportProjectToDirectory(client.Context(), &w.project, dir); webStatus(err) != 409 {
		t.Fatalf("colliding unmanaged file: err=%v, want 409", err)
	}

	files := readExport(t, dir)
	if files["checkout-flow.md"] != handAuthored {
		t.Fatalf("pre-existing unmanaged file was modified: %q", files["checkout-flow.md"])
	}
	if _, ok := files["other-doc.md"]; ok {
		t.Error("pre-flight collision check should fail atomically before writing other documents")
	}
	if _, ok := files[".context-atlas-export.json"]; ok {
		t.Error("manifest should not be written after a pre-flight collision")
	}
}

func TestSyncCommitsOnlyManifestManagedFilesAndLeavesUserWIPUntouched(t *testing.T) {
	if _, err := osexec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	runGit := func(args ...string) string {
		t.Helper()
		out, err := osexec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}

		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q")
	runGit("config", "user.name", "Test Author")
	runGit("config", "user.email", "test@example.com")

	// Stage an unrelated user file outside docs/context and place an untracked WIP file inside docs/context.
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("user wip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit("add", "README.md")
	contextDir := filepath.Join(dir, "docs", "context")
	if err := os.MkdirAll(contextDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(contextDir, "my-wip-notes.md"), []byte("do not commit\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	w.exportTo(t, dir)
	doc := w.createDoc(t, "checkout-flow", nil)
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()

	committed := runGit("show", "--pretty=", "--name-only", "HEAD")
	if strings.Contains(committed, "my-wip-notes.md") || strings.Contains(committed, "README.md") {
		t.Fatalf("sync commit swept non-managed user files:\n%s", committed)
	}
	if !strings.Contains(committed, "docs/context/checkout-flow.md") || !strings.Contains(committed, "docs/context/.context-atlas-export.json") {
		t.Fatalf("sync commit missing exported files:\n%s", committed)
	}
	status := runGit("status", "--porcelain")
	if !strings.Contains(status, "A  README.md") {
		t.Fatalf("unrelated staged README.md was disturbed:\n%s", status)
	}
	if !strings.Contains(status, "?? docs/context/my-wip-notes.md") {
		t.Fatalf("untracked user WIP file was disturbed:\n%s", status)
	}

	// Deleting the formal doc commits ONLY its removal + manifest update, still leaving WIP untouched.
	if err := actions.DeleteDocument(client.Context(), &w.editor, &w.project, &doc); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.SyncProject{ProjectID: w.project.ID}).AssertSucceeded()
	delCommit := runGit("show", "--pretty=", "--name-status", "HEAD")
	if strings.Contains(delCommit, "my-wip-notes.md") || strings.Contains(delCommit, "README.md") {
		t.Fatalf("delete sync commit swept user files:\n%s", delCommit)
	}
	if !strings.Contains(delCommit, "D\tdocs/context/checkout-flow.md") {
		t.Fatalf("delete sync commit did not record removal:\n%s", delCommit)
	}
}
