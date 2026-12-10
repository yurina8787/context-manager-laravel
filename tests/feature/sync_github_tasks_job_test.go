package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/httpclienttest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/tests"
)

func githubIssue(number int, title, state string) map[string]any {
	return map[string]any{
		"number": number, "title": title, "body": "Body of " + title, "state": state,
		"html_url": "https://github.com/acme/atlas/issues/" + itoa(int64(number)),
	}
}

func githubPR(number int, title, state string) map[string]any {
	item := githubIssue(number, title, state)
	item["html_url"] = "https://github.com/acme/atlas/pull/" + itoa(int64(number))
	item["pull_request"] = map[string]any{"url": "https://api.github.com/repos/acme/atlas/pulls/" + itoa(int64(number))}

	return item
}

func (w *workspace) useGitHubRepo(t *testing.T, repo string) {
	t.Helper()
	if err := actions.ConfigureProjectGitHubRepo(w.client.Context(), &w.owner, &w.project, repo); err != nil {
		t.Fatal(err)
	}
}

func (w workspace) githubTask(t *testing.T, source string, number int) models.Task {
	t.Helper()
	task, err := db.SelectOne[models.Task](w.client.Context(),
		"select * from tasks where project_id = ? and source = ? and external_number = ?", w.project.ID, source, number)
	if err != nil {
		t.Fatalf("%s #%d: %v", source, number, err)
	}

	return task
}

func TestTheGitHubSyncIsIdempotentAndKeepsTheBoardPeopleArranged(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.useGitHubRepo(t, "acme/atlas")
	doc := w.createDoc(t, "checkout-flow", nil)

	items := []map[string]any{
		githubIssue(1, "Orders lose their total", "open"),
		githubIssue(2, "Old bug", "closed"),
		githubPR(3, "Add order index", "open"),
		githubPR(4, "Merged refactor", "closed"),
	}
	github := httpclienttest.New(client).
		Respond("api.github.com/repos/acme/atlas/issues*", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			return httpclienttest.JSON(items)
		})).
		PreventStrayRequests()
	sync := jobs.SyncGitHubTasks{ProjectID: w.project.ID, ActorUserID: w.editor.ID}

	client.Attempt(sync).AssertSucceeded()
	client.AssertDatabaseCount("tasks", 4)
	github.AssertSent(func(req *httpclienttest.Request) bool {
		return req.Method == http.MethodGet &&
			strings.HasPrefix(req.URL, "https://api.github.com/repos/acme/atlas/issues?") &&
			strings.Contains(req.URL, "state=all") && strings.Contains(req.URL, "per_page=100") && strings.Contains(req.URL, "page=1") &&
			req.HasHeader("Accept", "application/vnd.github+json") && req.HasHeader("User-Agent", "context-atlas") &&
			req.Header.Get("Authorization") == ""
	})
	github.AssertSentCount(1)

	// Issues and pull requests are told apart, and their GitHub state picks the starting column.
	issue := w.githubTask(t, models.TaskSourceGitHubIssue, 1)
	if issue.Status != models.TaskStatusTodo || issue.ExternalURL == nil || *issue.ExternalURL != "https://github.com/acme/atlas/issues/1" {
		t.Fatalf("open issue: %+v", issue)
	}
	if got := w.githubTask(t, models.TaskSourceGitHubIssue, 2).Status; got != models.TaskStatusDone {
		t.Fatalf("closed issue in %s", got)
	}
	pr := w.githubTask(t, models.TaskSourceGitHubPR, 3)
	if pr.Status != models.TaskStatusReview || pr.CreatedByName != w.editor.Name+" (via GitHub sync)" || pr.CreatedByUserID != w.editor.ID {
		t.Fatalf("open pull request: %+v", pr)
	}
	if got := w.githubTask(t, models.TaskSourceGitHubPR, 4).Status; got != models.TaskStatusDone {
		t.Fatalf("closed pull request in %s", got)
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.github_synced", "target_id": itoa(w.project.ID)})

	// People move and link the issue by hand.
	if _, err := actions.MoveTaskPosition(client.Context(), &w.editor, &w.project, &issue, models.TaskStatusInProgress, 0); err != nil {
		t.Fatal(err)
	}
	node := "Order"
	if err := actions.UpdateTask(client.Context(), &w.editor, &w.project, &issue, actions.TaskInput{
		Title: issue.Title, Status: models.TaskStatusInProgress, LinkedDocID: &doc.ID, LinkedNode: &node, AssigneeUserID: &w.viewer.ID,
	}); err != nil {
		t.Fatal(err)
	}

	// GitHub changes: the issue is renamed, the closed issue is reopened, the open PR is merged.
	items[0]["title"] = "Orders lose their total on retry"
	items[1]["state"] = "open"
	items[2]["state"] = "closed"
	client.Attempt(sync).AssertSucceeded()
	client.Attempt(sync).AssertSucceeded()

	client.AssertDatabaseCount("tasks", 4)
	issue = w.githubTask(t, models.TaskSourceGitHubIssue, 1)
	if issue.Title != "Orders lose their total on retry" || issue.Status != models.TaskStatusInProgress ||
		issue.LinkedDocID == nil || *issue.LinkedDocID != doc.ID || issue.LinkedNode == nil || *issue.LinkedNode != "Order" ||
		issue.AssigneeUserID == nil || *issue.AssigneeUserID != w.viewer.ID {
		t.Fatalf("the sync overwrote what people arranged: %+v", issue)
	}
	if got := w.githubTask(t, models.TaskSourceGitHubIssue, 2).Status; got != models.TaskStatusTodo {
		t.Fatalf("a reopened issue should leave done, got %s", got)
	}
	if got := w.githubTask(t, models.TaskSourceGitHubPR, 3).Status; got != models.TaskStatusDone {
		t.Fatalf("a merged pull request should be done, got %s", got)
	}
	for _, status := range models.TaskStatuses {
		w.column(t, status)
	}

	audits, err := db.Select[models.AuditLog](client.Context(), "select * from audit_logs where action = ? order by id", "project.github_synced")
	if err != nil {
		t.Fatal(err)
	}
	if len(audits) != 3 || audits[0].Metadata.V["created"] != float64(4) || audits[2].Metadata.V["created"] != float64(0) || audits[2].Metadata.V["updated"] != float64(4) {
		t.Fatalf("sync audit entries: %+v", audits)
	}
}

func TestTheGitHubSyncSendsTheConfiguredTokenAndSkipsUnsafeLinks(t *testing.T) {
	client := tests.New(t)
	t.Setenv("GITHUB_TOKEN", "ghp_test")
	w := newWorkspace(t, client)
	w.useGitHubRepo(t, "acme/atlas")

	unsafe := githubIssue(9, strings.Repeat("Long title ", 40), "open")
	unsafe["html_url"] = "javascript:alert(1)"
	unsafe["body"] = nil
	github := httpclienttest.New(client).
		Respond("api.github.com/*", httpclienttest.JSON([]map[string]any{unsafe})).
		PreventStrayRequests()

	client.Attempt(jobs.SyncGitHubTasks{ProjectID: w.project.ID, ActorUserID: w.owner.ID}).AssertSucceeded()
	github.AssertSent(func(req *httpclienttest.Request) bool { return req.HasHeader("Authorization", "Bearer ghp_test") })

	task := w.githubTask(t, models.TaskSourceGitHubIssue, 9)
	if task.ExternalURL != nil || task.Description != "" || len([]rune(task.Title)) != 200 {
		t.Fatalf("unsafe item stored as %+v", task)
	}
}

func TestARefusedGitHubSyncIsRecordedNotRetried(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.useGitHubRepo(t, "acme/missing")
	httpclienttest.New(client).
		Respond("api.github.com/*", httpclienttest.JSON(map[string]any{"message": "Not Found"}).WithStatus(404)).
		PreventStrayRequests()

	client.Attempt(jobs.SyncGitHubTasks{ProjectID: w.project.ID, ActorUserID: w.editor.ID}).AssertSucceeded()
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.github_sync_failed", "target_id": itoa(w.project.ID)})
	client.AssertDatabaseCount("tasks", 0)

	// A repository stored around the validation is refused before any request is sent.
	exec(t, client, "update projects set github_repo = ? where id = ?", "../../evil", w.project.ID)
	client.Attempt(jobs.SyncGitHubTasks{ProjectID: w.project.ID, ActorUserID: w.editor.ID}).AssertSucceeded()
	if n := count(t, client, "select count(*) from audit_logs where action = ?", "project.github_sync_failed"); n != 2 {
		t.Fatalf("got %d failure entries, want 2", n)
	}
}

func TestAServerErrorFromGitHubIsRetried(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.useGitHubRepo(t, "acme/atlas")
	httpclienttest.New(client).Respond("api.github.com/*", httpclienttest.Status(502)).PreventStrayRequests()

	client.Attempt(jobs.SyncGitHubTasks{ProjectID: w.project.ID, ActorUserID: w.editor.ID}).AssertFailed()
	client.AssertDatabaseMissing("audit_logs", db.Values{"action": "project.github_synced"})
}
