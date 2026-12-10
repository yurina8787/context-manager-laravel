package actions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/internal/atlas"
	"app/models"
	"app/policies"
)

// exportSubdir is where documents land inside the export directory.
var exportSubdir = filepath.Join("docs", "context")

// ExportSummary says what an export did.
type ExportSummary struct {
	Directory string
	Written   int
	Removed   []string
	// Committed is true when a git commit recorded the change.
	Committed bool
	// GitNote explains why git was left alone or failed. The files are exported either way.
	GitNote string
}

func exportDirectory(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	switch {
	case dir == "":
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "Set a git export path first.")
	case !filepath.IsAbs(dir):
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "The git export path must be absolute.")
	case slices.Contains(strings.Split(filepath.ToSlash(dir), "/"), ".."):
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "The git export path must not contain '..'.")
	}

	return filepath.Clean(dir), nil
}

// ExportProjectToDirectory writes the project's formal documents to <dir>/docs/context/<slug>.md and
// removes exported files whose documents are gone. Simulations and comments are never exported.
func ExportProjectToDirectory(ctx context.Context, project *models.Project, targetDir string) (ExportSummary, error) {
	dir, err := exportDirectory(targetDir)
	if err != nil {
		return ExportSummary{}, err
	}
	docs, err := model.Query[models.Document]().Where("project_id", "=", project.ID).OrderBy("slug").Get(ctx)
	if err != nil {
		return ExportSummary{}, err
	}

	contextDir := filepath.Join(dir, exportSubdir)
	if err := os.MkdirAll(contextDir, 0o755); err != nil {
		return ExportSummary{}, err
	}

	summary := ExportSummary{Directory: dir}
	keep := make(map[string]bool, len(docs))
	for _, doc := range docs {
		name := doc.Slug + ".md"
		if _, err := atlas.ValidateFilename(name); err != nil {
			return summary, fmt.Errorf("document %d has an unexportable slug: %w", doc.ID, err)
		}
		if err := writeFileAtomically(contextDir, name, atlas.SerializeDocument(atlasDocument(doc))); err != nil {
			return summary, err
		}
		keep[name] = true
		summary.Written++
	}

	if summary.Removed, err = removeStaleExports(contextDir, keep); err != nil {
		return summary, err
	}

	if err := model.Update(ctx, project, db.Values{"last_synced_at": date.Now(ctx).UTC()}); err != nil {
		return summary, err
	}
	commitExport(ctx, project, dir, &summary)

	return summary, nil
}

func writeFileAtomically(dir, name, content string) error {
	tmp, err := os.CreateTemp(dir, ".export-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()

	if _, err := tmp.WriteString(content); err != nil {
		_ = tmp.Close()

		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()

		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

func removeStaleExports(dir string, keep map[string]bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var removed []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".md") || keep[name] {
			continue
		}
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}

	return removed, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}

	return strings.TrimSpace(out.String()), nil
}

// commitExport records the export in git when the directory is a repository, on its current
// branch and only when the configured branch (if any) matches. A git problem never fails the export.
func commitExport(ctx context.Context, project *models.Project, dir string, summary *ExportSummary) {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		return
	}

	branch, err := git(ctx, dir, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		summary.GitNote = err.Error()

		return
	}
	if project.GitBranch != nil && *project.GitBranch != "" && *project.GitBranch != branch {
		summary.GitNote = fmt.Sprintf("on branch %q, not %q: exported without committing", branch, *project.GitBranch)

		return
	}

	subdir := filepath.ToSlash(exportSubdir)
	if _, err := git(ctx, dir, "add", "-A", "--", subdir); err != nil {
		summary.GitNote = err.Error()

		return
	}
	changed, err := git(ctx, dir, "status", "--porcelain", "--", subdir)
	if err != nil || changed == "" {
		if err != nil {
			summary.GitNote = err.Error()
		}

		return
	}

	args := []string{"-c", "commit.gpgsign=false"}
	if email, _ := git(ctx, dir, "config", "user.email"); email == "" {
		args = append(args, "-c", "user.name=Context Atlas", "-c", "user.email=context-atlas@localhost")
	}
	args = append(args, "commit", "--no-verify", "-m", "docs(context): sync "+project.Slug, "--", subdir)
	if _, err := git(ctx, dir, args...); err != nil {
		summary.GitNote = err.Error()

		return
	}
	summary.Committed = true
}

// SyncProjectJob exports a project's documents in the background. It lives here, and jobs.SyncProject
// aliases it, because RequestProjectSync queues it and jobs imports actions.
type SyncProjectJob struct {
	ProjectID   int64
	ActorUserID int64
}

func (SyncProjectJob) JobName() string { return "projects.sync" }

func (j SyncProjectJob) Handle(ctx context.Context) error {
	project, err := model.Find[models.Project](ctx, j.ProjectID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if project.GitExportPath == nil || strings.TrimSpace(*project.GitExportPath) == "" {
		return nil
	}

	summary, err := ExportProjectToDirectory(ctx, &project, *project.GitExportPath)
	if err != nil {
		var rejection *Rejection
		if errors.As(err, &rejection) {
			// A bad path will not fix itself, so record the failure instead of retrying.
			RecordOutside(ctx, Entry{
				Actor: actorOf(j.ActorUserID), Action: "project.sync_failed", TargetType: "project", TargetID: idString(project.ID),
				Metadata: map[string]any{"reason": rejection.Message},
			})

			return nil
		}

		return err
	}

	return Record(ctx, Entry{
		Actor: actorOf(j.ActorUserID), Action: "project.synced", TargetType: "project", TargetID: idString(project.ID),
		Metadata: map[string]any{"written": summary.Written, "removed": len(summary.Removed), "committed": summary.Committed, "git_note": summary.GitNote},
	})
}

func actorOf(id int64) *int64 {
	if id == 0 {
		return nil
	}

	return &id
}

// RequestProjectSync queues an export of the project to its configured git directory.
func RequestProjectSync(ctx context.Context, actor *models.User, project *models.Project) error {
	if err := authorize(ctx, actor, policies.SyncProject(project)); err != nil {
		return err
	}
	if project.GitExportPath == nil {
		return reject(http.StatusUnprocessableEntity, "git_export_path", "Set a git export path first.")
	}
	if _, err := exportDirectory(*project.GitExportPath); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := Record(ctx, Entry{Actor: &actor.ID, Action: "project.sync_requested", TargetType: "project", TargetID: idString(project.ID)}); err != nil {
			return err
		}
		_, err := queue.Dispatch(ctx, SyncProjectJob{ProjectID: project.ID, ActorUserID: actor.ID})

		return err
	})
}
