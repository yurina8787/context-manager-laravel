package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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

const exportManifestFile = ".context-atlas-export.json"

type exportManifest struct {
	ProjectSlug string   `json:"project_slug"`
	Files       []string `json:"files"`
}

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

	cleaned := filepath.Clean(dir)
	root := strings.TrimSpace(os.Getenv("GIT_EXPORT_ROOT"))
	if root == "" {
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "GIT_EXPORT_ROOT must be configured on the server before enabling git sync.")
	}
	cleanRoot, err := resolveExistingPath(filepath.Clean(root))
	if err != nil {
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "Configured GIT_EXPORT_ROOT is invalid.")
	}
	resolvedTarget, err := resolveExistingPath(cleaned)
	if err != nil {
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "The git export path could not be resolved.")
	}
	rel, err := filepath.Rel(cleanRoot, resolvedTarget)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", reject(http.StatusUnprocessableEntity, "git_export_path", "The git export path must be inside GIT_EXPORT_ROOT.")
	}

	return cleaned, nil
}

// resolveExistingPath resolves symlinks on the deepest existing ancestor so non-existent leaf
// directories can still be checked safely against an allowlisted root.
func resolveExistingPath(p string) (string, error) {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		return resolved, nil
	}
	if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(p)
	if parent == p {
		return p, nil
	}
	resolvedParent, err := resolveExistingPath(parent)
	if err != nil {
		return "", err
	}

	return filepath.Join(resolvedParent, filepath.Base(p)), nil
}

func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return reject(http.StatusUnprocessableEntity, "git_export_path", "Export directories must not be symlinks.")
	}

	return nil
}

// ExportProjectToDirectory writes the project's formal documents to <dir>/docs/context/<slug>.md and
// removes only stale files previously exported by this project (tracked via manifest). Simulations,
// comments, and pre-existing user-authored files are never touched.
func ExportProjectToDirectory(ctx context.Context, project *models.Project, targetDir string) (ExportSummary, error) {
	dir, err := exportDirectory(targetDir)
	if err != nil {
		return ExportSummary{}, err
	}
	docs, err := model.Query[models.Document]().Where("project_id", "=", project.ID).OrderBy("slug").Get(ctx)
	if err != nil {
		return ExportSummary{}, err
	}

	if err := rejectSymlink(dir); err != nil {
		return ExportSummary{}, err
	}
	docsDir := filepath.Join(dir, "docs")
	contextDir := filepath.Join(dir, exportSubdir)
	if err := rejectSymlink(docsDir); err != nil {
		return ExportSummary{}, err
	}
	if err := rejectSymlink(contextDir); err != nil {
		return ExportSummary{}, err
	}
	if err := os.MkdirAll(contextDir, 0o755); err != nil {
		return ExportSummary{}, err
	}

	prevManifest, err := readManifest(contextDir)
	if err != nil {
		return ExportSummary{}, err
	}
	if prevManifest.ProjectSlug != "" && prevManifest.ProjectSlug != project.Slug {
		return ExportSummary{}, reject(http.StatusConflict, "git_export_path", "This directory is already managed by another project.")
	}

	prevManaged := make(map[string]bool, len(prevManifest.Files))
	for _, name := range prevManifest.Files {
		prevManaged[name] = true
	}

	// Pre-flight all target filenames before touching disk so an unexportable slug or a collision
	// with a pre-existing unmanaged file fails atomically without partial writes.
	exportTargets := make([]string, len(docs))
	for i, doc := range docs {
		name := doc.Slug + ".md"
		if _, err := atlas.ValidateFilename(name); err != nil {
			return ExportSummary{}, fmt.Errorf("document %d has an unexportable slug: %w", doc.ID, err)
		}
		target := filepath.Join(contextDir, name)
		if err := rejectSymlink(target); err != nil {
			return ExportSummary{}, err
		}
		if !prevManaged[name] {
			if _, err := os.Lstat(target); err == nil {
				return ExportSummary{}, reject(http.StatusConflict, "git_export_path", fmt.Sprintf("Refusing to overwrite unmanaged file %q.", name))
			} else if !os.IsNotExist(err) {
				return ExportSummary{}, err
			}
		}
		exportTargets[i] = name
	}

	summary := ExportSummary{Directory: dir}
	keep := make(map[string]bool, len(docs))
	exportedFiles := make([]string, 0, len(docs))
	for i, doc := range docs {
		name := exportTargets[i]
		if err := writeFileAtomically(contextDir, name, atlas.SerializeDocument(atlasDocument(doc))); err != nil {
			return summary, err
		}
		keep[name] = true
		exportedFiles = append(exportedFiles, name)
		summary.Written++
	}

	if summary.Removed, err = removeStaleManifestExports(contextDir, prevManifest.Files, keep); err != nil {
		return summary, err
	}
	if err := writeManifest(contextDir, exportManifest{ProjectSlug: project.Slug, Files: exportedFiles}); err != nil {
		return summary, err
	}

	if err := model.Update(ctx, project, db.Values{"last_synced_at": date.Now(ctx).UTC()}); err != nil {
		return summary, err
	}
	commitExport(ctx, project, dir, exportedFiles, &summary)

	return summary, nil
}

func readManifest(dir string) (exportManifest, error) {
	raw, err := os.ReadFile(filepath.Join(dir, exportManifestFile))
	if os.IsNotExist(err) {
		return exportManifest{}, nil
	}
	if err != nil {
		return exportManifest{}, err
	}
	var m exportManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return exportManifest{}, fmt.Errorf("read export manifest: %w", err)
	}

	return m, nil
}

func writeManifest(dir string, m exportManifest) error {
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}

	return writeFileAtomically(dir, exportManifestFile, string(raw)+"\n")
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

func removeStaleManifestExports(dir string, previous []string, keep map[string]bool) ([]string, error) {
	var removed []string
	for _, name := range previous {
		if keep[name] {
			continue
		}
		if _, err := atlas.ValidateFilename(name); err != nil {
			continue
		}
		target := filepath.Join(dir, name)
		info, err := os.Lstat(target)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return removed, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		if err := os.Remove(target); err != nil {
			return removed, err
		}
		removed = append(removed, name)
	}

	return removed, nil
}

func git(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	safeArgs := append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "core.fsmonitor=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", safeArgs...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errOut.String()))
	}

	return strings.TrimSpace(out.String()), nil
}

// commitExport records the export in git when the directory is a repository, on its current
// branch and only when the configured branch (if any) matches. Only manifest-managed files and the
// manifest itself are staged and committed so user WIP files are never swept in. A git problem
// never fails the export.
func commitExport(ctx context.Context, project *models.Project, dir string, exportedFiles []string, summary *ExportSummary) {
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
	existingPaths := make([]string, 0, len(exportedFiles)+1)
	existingPaths = append(existingPaths, subdir+"/"+exportManifestFile)
	for _, name := range exportedFiles {
		existingPaths = append(existingPaths, subdir+"/"+name)
	}

	if _, err := git(ctx, dir, append([]string{"add", "--"}, existingPaths...)...); err != nil {
		summary.GitNote = err.Error()

		return
	}

	managedPaths := append([]string(nil), existingPaths...)
	if len(summary.Removed) > 0 {
		removedPaths := make([]string, 0, len(summary.Removed))
		for _, name := range summary.Removed {
			removedPaths = append(removedPaths, subdir+"/"+name)
		}
		// Only stage deletions for paths tracked in git; git add fails on missing untracked pathspecs.
		trackedRaw, err := git(ctx, dir, append([]string{"ls-files", "--"}, removedPaths...)...)
		if err != nil {
			summary.GitNote = err.Error()

			return
		}
		var trackedRemoved []string
		for _, line := range strings.Split(trackedRaw, "\n") {
			if p := strings.TrimSpace(line); p != "" {
				trackedRemoved = append(trackedRemoved, p)
			}
		}
		if len(trackedRemoved) > 0 {
			if _, err := git(ctx, dir, append([]string{"add", "-A", "--"}, trackedRemoved...)...); err != nil {
				summary.GitNote = err.Error()

				return
			}
			managedPaths = append(managedPaths, trackedRemoved...)
		}
	}

	changed, err := git(ctx, dir, append([]string{"status", "--porcelain", "--"}, managedPaths...)...)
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
	args = append(args, "commit", "--no-verify", "-m", "docs(context): sync "+project.Slug, "--")
	args = append(args, managedPaths...)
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

var gitBranchPattern = regexp.MustCompile(`^[A-Za-z0-9._/-]+$`)

// GitExportRootConfigured reports whether the server has configured an allowlisted export root.
func GitExportRootConfigured() bool {
	return strings.TrimSpace(os.Getenv("GIT_EXPORT_ROOT")) != ""
}

type GitSyncConfigInput struct {
	GitExportPath string
	GitBranch     string
}

func validateGitBranch(branch string) error {
	if branch == "" {
		return nil
	}
	if len(branch) > 200 ||
		!gitBranchPattern.MatchString(branch) ||
		strings.HasPrefix(branch, "-") ||
		strings.HasPrefix(branch, "/") ||
		strings.HasPrefix(branch, ".") ||
		strings.HasSuffix(branch, "/") ||
		strings.HasSuffix(branch, ".") ||
		strings.HasSuffix(branch, ".lock") ||
		strings.Contains(branch, "..") ||
		strings.Contains(branch, "//") ||
		strings.Contains(branch, "@{") {
		return reject(http.StatusUnprocessableEntity, "git_branch", "Use a valid git branch name.")
	}

	return nil
}

// ConfigureProjectGitSync sets or clears a project's git export directory and branch.
// Only administrators may configure it, and non-empty paths require GIT_EXPORT_ROOT.
func ConfigureProjectGitSync(ctx context.Context, actor *models.User, project *models.Project, input GitSyncConfigInput) error {
	if err := authorize(ctx, actor, policies.ManageProjects()); err != nil {
		return err
	}

	rawPath := strings.TrimSpace(input.GitExportPath)
	branch := strings.TrimSpace(input.GitBranch)

	var pathPtr *string
	if rawPath != "" {
		if !GitExportRootConfigured() {
			return reject(http.StatusUnprocessableEntity, "git_export_path", "GIT_EXPORT_ROOT must be configured on the server before enabling git sync.")
		}
		cleaned, err := exportDirectory(rawPath)
		if err != nil {
			return err
		}
		if err := rejectSymlink(cleaned); err != nil {
			return err
		}
		pathPtr = &cleaned
	}

	if err := validateGitBranch(branch); err != nil {
		return err
	}
	var branchPtr *string
	if branch != "" {
		branchPtr = &branch
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"git_export_path": pathPtr, "git_branch": branchPtr}
		if err := model.Update(ctx, project, values); err != nil {
			return err
		}
		project.GitExportPath = pathPtr
		project.GitBranch = branchPtr

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.git_sync_configured", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"configured": pathPtr != nil, "git_branch": branch},
		})
	})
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
