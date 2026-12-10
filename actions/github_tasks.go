package actions

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/httpclient"
	"go.laravel.com/model"
	"go.laravel.com/queue"

	"app/models"
	"app/policies"
)

const (
	githubPerPage  = 100
	githubMaxPages = 5
	maxGitHubRepo  = 200
	maxExternalURL = 500
)

var githubRepoPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$`)

// validateGitHubRepo accepts only an owner/repo slug, so the stored value can never steer
// a request to another host or path.
func validateGitHubRepo(repo string) error {
	owner, name, _ := strings.Cut(repo, "/")
	if len(repo) > maxGitHubRepo || !githubRepoPattern.MatchString(repo) || strings.Contains(repo, "..") || owner == "." || name == "." {
		return reject(http.StatusUnprocessableEntity, "github_repo", "Use a GitHub repository like owner/repo.")
	}

	return nil
}

func equalStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// ConfigureProjectGitHubRepo sets or, given an empty repo, clears the repository that feeds the board.
// Changing or clearing the repository removes previously synced GitHub cards so another repository's
// issue numbers never overwrite existing cards or inherit their links and assignees.
func ConfigureProjectGitHubRepo(ctx context.Context, actor *models.User, project *models.Project, repo string) error {
	if err := authorize(ctx, actor, policies.ConfigureGitHubSync(project)); err != nil {
		return err
	}
	repo = strings.TrimSpace(repo)
	var repoPtr *string
	if repo != "" {
		if err := validateGitHubRepo(repo); err != nil {
			return err
		}
		repoPtr = &repo
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		locked, err := lockProjectBoard(ctx, project.ID)
		if err != nil {
			return err
		}

		cleared := 0
		if !equalStringPtr(locked.GitHubRepo, repoPtr) {
			stale, err := model.Query[models.Task]().
				Where("project_id", "=", project.ID).
				WhereIn("source", []string{models.TaskSourceGitHubIssue, models.TaskSourceGitHubPR}).
				LockForUpdate().
				Get(ctx)
			if err != nil {
				return err
			}
			emptied := map[string]bool{}
			for i := range stale {
				emptied[stale[i].Status] = true
				if err := model.Delete(ctx, &stale[i]); err != nil {
					return err
				}
				cleared++
			}
			for status := range emptied {
				if err := compactColumn(ctx, project.ID, status); err != nil {
					return err
				}
			}
		}

		if err := model.Update(ctx, &locked, db.Values{"github_repo": repoPtr}); err != nil {
			return err
		}
		locked.GitHubRepo = repoPtr
		*project = locked

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.github_repo_configured", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"github_repo": repo, "cleared_github_tasks": cleared},
		})
	})
}

// RequestGitHubTasksSync queues a refresh of the board from the project's GitHub repository.
func RequestGitHubTasksSync(ctx context.Context, actor *models.User, project *models.Project) error {
	if err := authorize(ctx, actor, policies.SyncGitHubTasks(project)); err != nil {
		return err
	}
	if project.GitHubRepo == nil || *project.GitHubRepo == "" {
		return reject(http.StatusUnprocessableEntity, "github_repo", "Set a GitHub repository first.")
	}

	// Dispatching inside the transaction holds the job until the audit entry commits.
	return db.Transaction(ctx, func(ctx context.Context) error {
		if err := Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.github_sync_requested", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"github_repo": *project.GitHubRepo},
		}); err != nil {
			return err
		}
		_, err := queue.Dispatch(ctx, SyncGitHubTasksJob{ProjectID: project.ID, ActorUserID: actor.ID})

		return err
	})
}

// SyncGitHubTasksJob refreshes a project's board from GitHub. It lives here, and jobs.SyncGitHubTasks
// aliases it, because RequestGitHubTasksSync queues it and jobs imports actions.
type SyncGitHubTasksJob struct {
	ProjectID   int64
	ActorUserID int64
}

func (SyncGitHubTasksJob) JobName() string { return "projects.github_tasks_sync" }

func (SyncGitHubTasksJob) JobOptions() queue.Options {
	return queue.Options{Timeout: 2 * time.Minute}
}

func (j SyncGitHubTasksJob) Handle(ctx context.Context) error {
	project, err := model.Find[models.Project](ctx, j.ProjectID)
	if db.IsNotFound(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if project.GitHubRepo == nil || *project.GitHubRepo == "" {
		return nil
	}

	summary, err := SyncProjectGitHubTasks(ctx, j.ActorUserID, &project)
	if rejection, ok := errors.AsType[*Rejection](err); ok {
		// A missing repository or a refused token will not fix itself, so record it instead of retrying.
		RecordOutside(ctx, Entry{
			Actor: actorOf(j.ActorUserID), Action: "project.github_sync_failed", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"reason": rejection.Message, "github_repo": *project.GitHubRepo},
		})

		return nil
	}
	if err != nil {
		return err
	}
	if summary.Aborted {
		return nil
	}

	return Record(ctx, Entry{
		Actor: actorOf(j.ActorUserID), Action: "project.github_synced", TargetType: "project", TargetID: idString(project.ID),
		Metadata: map[string]any{"github_repo": *project.GitHubRepo, "created": summary.Created, "updated": summary.Updated},
	})
}

// GitHubSyncSummary counts what a sync did.
type GitHubSyncSummary struct {
	Created int
	Updated int
	Aborted bool
}

type githubRepoMeta struct {
	Private *bool `json:"private"`
}

type githubItem struct {
	Number      int64     `json:"number"`
	Title       string    `json:"title"`
	Body        *string   `json:"body"`
	State       string    `json:"state"`
	HTMLURL     string    `json:"html_url"`
	PullRequest *struct{} `json:"pull_request"`
}

func (item githubItem) source() string {
	if item.PullRequest != nil {
		return models.TaskSourceGitHubPR
	}

	return models.TaskSourceGitHubIssue
}

// openStatus is the column an open item starts in, or returns to when it is reopened.
func (item githubItem) openStatus() string {
	if item.PullRequest != nil {
		return models.TaskStatusReview
	}

	return models.TaskStatusTodo
}

func (item githubItem) closed() bool { return item.State == "closed" }

func (item githubItem) externalURL() *string {
	parsed, err := url.Parse(item.HTMLURL)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || len(item.HTMLURL) > maxExternalURL {
		return nil
	}

	return &item.HTMLURL
}

func truncateRunes(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}

	return string(runes[:n])
}

// fetchGitHubItems reads every issue and pull request of the repository, up to githubMaxPages pages.
// When the shared server GITHUB_TOKEN is configured, it verifies the repository is public before
// fetching issues so project owners cannot read private repositories via the server token.
func fetchGitHubItems(ctx context.Context, repo string) ([]githubItem, error) {
	if err := validateGitHubRepo(repo); err != nil {
		return nil, err
	}
	owner, name, _ := strings.Cut(repo, "/")

	baseClient := httpclient.URLParameters("owner", owner, "repo", name).
		Accept("application/vnd.github+json").
		UserAgent("context-atlas").
		Timeout(20 * time.Second)
	if token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN")); token != "" {
		baseClient = baseClient.Token(token)
		metaRes, err := baseClient.Get(ctx, "https://api.github.com/repos/{owner}/{repo}")
		if err != nil {
			return nil, err
		}
		if httpclient.PermanentStatus(metaRes.Status) {
			return nil, reject(http.StatusUnprocessableEntity, "github_repo", fmt.Sprintf("GitHub repository %s is not available as a public repository.", repo))
		}
		if err := metaRes.EnsureSuccessful(); err != nil {
			return nil, err
		}
		meta, err := metaRes.JSON[githubRepoMeta]()
		if err != nil {
			return nil, err
		}
		if meta.Private == nil || *meta.Private {
			return nil, reject(http.StatusUnprocessableEntity, "github_repo", fmt.Sprintf("GitHub repository %s is not available as a public repository.", repo))
		}
	}

	client := baseClient.
		QueryParam("state", "all").
		QueryParam("per_page", strconv.Itoa(githubPerPage))

	var items []githubItem
	for page := 1; page <= githubMaxPages; page++ {
		res, err := client.QueryParam("page", strconv.Itoa(page)).Get(ctx, "https://api.github.com/repos/{owner}/{repo}/issues")
		if err != nil {
			return nil, err
		}
		if httpclient.PermanentStatus(res.Status) {
			return nil, reject(http.StatusUnprocessableEntity, "github_repo", fmt.Sprintf("GitHub refused to list %s (HTTP %d).", repo, res.Status))
		}
		if err := res.EnsureSuccessful(); err != nil {
			return nil, err
		}
		batch, err := res.JSON[[]githubItem]()
		if err != nil {
			return nil, err
		}
		items = append(items, batch...)
		if len(batch) < githubPerPage {
			break
		}
	}

	return items, nil
}

type githubKey struct {
	source string
	number int64
}

// SyncProjectGitHubTasks upserts one task per GitHub issue and pull request, keyed by its source and
// number, so syncing again never duplicates a card. A closed item moves to done and a reopened one
// leaves done; otherwise the column, position, links and assignee people chose are kept.
func SyncProjectGitHubTasks(ctx context.Context, actorUserID int64, project *models.Project) (GitHubSyncSummary, error) {
	if project.GitHubRepo == nil || *project.GitHubRepo == "" {
		return GitHubSyncSummary{}, reject(http.StatusUnprocessableEntity, "github_repo", "Set a GitHub repository first.")
	}
	actor, err := model.Find[models.User](ctx, actorUserID)
	if db.IsNotFound(err) {
		return GitHubSyncSummary{}, reject(http.StatusUnprocessableEntity, "", "The user who asked for the sync no longer exists.")
	}
	if err != nil {
		return GitHubSyncSummary{}, err
	}

	requestedRepo := *project.GitHubRepo
	items, err := fetchGitHubItems(ctx, requestedRepo)
	if err != nil {
		return GitHubSyncSummary{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (GitHubSyncSummary, error) {
		locked, err := lockProjectBoard(ctx, project.ID)
		if err != nil {
			return GitHubSyncSummary{}, err
		}
		if locked.GitHubRepo == nil || *locked.GitHubRepo != requestedRepo {
			return GitHubSyncSummary{Aborted: true}, nil
		}
		existing, err := model.Query[models.Task]().
			Where("project_id", "=", project.ID).
			WhereIn("source", []string{models.TaskSourceGitHubIssue, models.TaskSourceGitHubPR}).
			LockForUpdate().
			Get(ctx)
		if err != nil {
			return GitHubSyncSummary{}, err
		}
		byKey := make(map[githubKey]models.Task, len(existing))
		for _, task := range existing {
			if task.ExternalNumber != nil {
				byKey[githubKey{task.Source, *task.ExternalNumber}] = task
			}
		}

		ends := map[string]int64{}
		nextPosition := func(status string) (int64, error) {
			if _, ok := ends[status]; !ok {
				ids, err := lockColumn(ctx, project.ID, status)
				if err != nil {
					return 0, err
				}
				ends[status] = int64(len(ids))
			}
			ends[status]++

			return ends[status] - 1, nil
		}

		by := stampFor(ctx, &actor, "GitHub sync")
		var summary GitHubSyncSummary
		emptied := map[string]bool{}
		for _, item := range items {
			if item.Number <= 0 {
				continue
			}
			title := truncateRunes(strings.TrimSpace(item.Title), maxTaskTitleChars)
			if title == "" {
				title = fmt.Sprintf("#%d", item.Number)
			}
			description := ""
			if item.Body != nil {
				description = truncateRunes(*item.Body, maxTaskDescriptionChars)
			}

			task, found := byKey[githubKey{item.source(), item.Number}]
			if !found {
				status := item.openStatus()
				if item.closed() {
					status = models.TaskStatusDone
				}
				position, err := nextPosition(status)
				if err != nil {
					return summary, err
				}
				number := item.Number
				task = models.Task{
					ProjectID: project.ID, Title: title, Description: description, Status: status,
					Source: item.source(), ExternalNumber: &number, ExternalURL: item.externalURL(), Position: position,
					CreatedByUserID: by.UserID, CreatedByName: by.Name, CreatedAt: by.At,
					UpdatedByUserID: by.UserID, UpdatedByName: by.Name, UpdatedAt: by.At,
				}
				if err := model.Create(ctx, &task); err != nil {
					return summary, err
				}
				byKey[githubKey{task.Source, number}] = task
				summary.Created++

				continue
			}

			externalURL := item.externalURL()
			status := task.Status
			switch {
			case item.closed() && task.Status != models.TaskStatusDone:
				status = models.TaskStatusDone
			case !item.closed() && task.Status == models.TaskStatusDone:
				status = item.openStatus()
			}
			if task.Title == title && task.Description == description && equalStringPtr(task.ExternalURL, externalURL) && status == task.Status {
				continue
			}

			values := db.Values{
				"title": title, "description": description, "external_url": externalURL,
				"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
			}
			if status != task.Status {
				position, err := nextPosition(status)
				if err != nil {
					return summary, err
				}
				values["status"], values["position"] = status, position
				emptied[task.Status] = true
			}
			if err := model.Update(ctx, &task, values); err != nil {
				return summary, err
			}
			summary.Updated++
		}

		for status := range emptied {
			if err := compactColumn(ctx, project.ID, status); err != nil {
				return summary, err
			}
		}

		return summary, nil
	})
}
