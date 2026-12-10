package feature_test

import (
	"os"
	"path/filepath"
	"testing"

	"go.laravel.com/db"

	"app/models"
	"app/tests"
)

func TestAdminProjectsAndGitSyncRequireAdminAccess(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	syncPath := "/admin/projects/" + w.project.Slug + "/git-sync"

	client.Get("/admin/projects").AssertRedirect("/login")
	client.PatchJSON(syncPath, map[string]any{"git_export_path": ""}).AssertUnauthorized()

	for _, user := range []*models.User{&w.owner, &w.editor, &w.viewer, &w.outsider} {
		w.as(user).Get("/admin/projects").AssertForbidden()
		w.as(user).PatchJSON(syncPath, map[string]any{"git_export_path": ""}).AssertForbidden()
	}

	w.as(&w.admin).Get("/admin/projects").AssertOK().AssertInertia("Admin/Projects").AssertSee(w.project.Name)
}

func TestAdminGitSyncRefusesPathWhenExportRootIsUnset(t *testing.T) {
	t.Setenv("GIT_EXPORT_ROOT", "")
	client := tests.New(t)
	w := newWorkspace(t, client)
	dir := t.TempDir()
	syncPath := "/admin/projects/" + w.project.Slug + "/git-sync"

	w.as(&w.admin).Get("/admin/projects").AssertOK().AssertInertia("Admin/Projects").AssertProp("gitExportRootConfigured", false)
	w.as(&w.admin).PatchJSON(syncPath, map[string]any{"git_export_path": dir, "git_branch": "main"}).AssertUnprocessable()

	fresh, err := db.SelectOne[models.Project](client.Context(), "select * from projects where id = ?", w.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.GitExportPath != nil {
		t.Fatalf("git_export_path should remain nil when GIT_EXPORT_ROOT is unset, got %q", *fresh.GitExportPath)
	}
}

func TestAdminGitSyncValidatesExportRootAndBranchAndAudits(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	inside := filepath.Join(root, "atlas-repo")
	if err := os.MkdirAll(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(root, "symlink-repo")
	if err := os.Symlink(outside, linkPath); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_EXPORT_ROOT", root)

	client := tests.New(t)
	w := newWorkspace(t, client)
	syncPath := "/admin/projects/" + w.project.Slug + "/git-sync"

	w.as(&w.admin).Get("/admin/projects").AssertOK().AssertProp("gitExportRootConfigured", true)

	for _, bad := range []string{outside, "relative/repo", filepath.Join(root, "..", "escape"), linkPath} {
		w.as(&w.admin).PatchJSON(syncPath, map[string]any{"git_export_path": bad}).AssertUnprocessable()
	}
	for _, badBranch := range []string{"-flag", "bad..branch", "has space", "bad//branch", "ref.lock"} {
		w.as(&w.admin).PatchJSON(syncPath, map[string]any{"git_export_path": inside, "git_branch": badBranch}).AssertUnprocessable()
	}

	w.as(&w.admin).PatchJSON(syncPath, map[string]any{"git_export_path": inside, "git_branch": "docs/context"}).AssertSuccessful()
	client.AssertDatabaseHas("audit_logs", db.Values{
		"action":        "project.git_sync_configured",
		"actor_user_id": w.admin.ID,
		"target_id":     itoa(w.project.ID),
	})

	fresh, err := db.SelectOne[models.Project](client.Context(), "select * from projects where id = ?", w.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fresh.GitExportPath == nil || *fresh.GitExportPath != inside {
		t.Fatalf("git_export_path = %v, want %q", fresh.GitExportPath, inside)
	}
	if fresh.GitBranch == nil || *fresh.GitBranch != "docs/context" {
		t.Fatalf("git_branch = %v, want docs/context", fresh.GitBranch)
	}

	// Admin Projects page sees the configured path and branch.
	w.as(&w.admin).Get("/admin/projects").AssertOK().AssertInertia("Admin/Projects").AssertSee(inside).AssertSee("docs/context")

	// Workspace page exposes hasGitSync=true without leaking the filesystem path or branch.
	w.as(&w.editor).Get(w.base()).AssertOK().AssertInertia("Projects/Show").
		AssertProp("hasGitSync", true).
		AssertDontSee(inside).
		AssertDontSee("docs/context")

	// Unsetting GIT_EXPORT_ROOT stops previously configured exports at request time,
	// while still letting an admin clear the stored path.
	t.Setenv("GIT_EXPORT_ROOT", "")
	w.as(&w.editor).PostJSON(w.base()+"/sync", nil).AssertUnprocessable()
	w.as(&w.admin).PatchJSON(syncPath, map[string]any{"git_export_path": "", "git_branch": ""}).AssertSuccessful()
	w.as(&w.editor).Get(w.base()).AssertOK().AssertProp("hasGitSync", false)
}

func TestWorkspaceShowProvidesPropsWithoutLeakingGitPath(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "overview-doc", map[string]any{"title": "Overview", "category": "architecture"})
	w.simulate(t, "draft-sim")

	res := w.as(&w.viewer).Get(w.base()).AssertOK().AssertInertia("Projects/Show")
	res.AssertProp("hasGitSync", false).
		AssertSee("Overview").
		AssertSee("draft-sim")
}
