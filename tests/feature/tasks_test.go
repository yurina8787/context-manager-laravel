package feature_test

import (
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/queuetest"

	"app/actions"
	"app/jobs"
	"app/models"
	"app/tests"
)

func (w workspace) task(t *testing.T, title, status string) models.Task {
	t.Helper()
	task, err := actions.CreateTask(w.client.Context(), &w.editor, &w.project, actions.TaskInput{Title: title, Status: status})
	if err != nil {
		t.Fatal(err)
	}

	return task
}

func (w workspace) taskPath(task models.Task) string { return w.base() + "/tasks/" + itoa(task.ID) }

// column returns the titles of a column's tasks in board order and fails unless positions run 0..n-1.
func (w workspace) column(t *testing.T, status string) []string {
	t.Helper()
	rows, err := db.Select[models.Task](w.client.Context(),
		"select * from tasks where project_id = ? and status = ? order by position, id", w.project.ID, status)
	if err != nil {
		t.Fatal(err)
	}
	titles := make([]string, 0, len(rows))
	for i, row := range rows {
		if row.Position != int64(i) {
			t.Fatalf("%s column positions are not contiguous: %+v", status, rows)
		}
		titles = append(titles, row.Title)
	}

	return titles
}

func assertTitles(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestTaskRolesAreEnforced(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	path := w.base() + "/tasks"
	existing := w.task(t, "Write the spec", models.TaskStatusTodo)
	body := map[string]any{"title": "Ship it"}

	// Outsiders cannot learn the project exists.
	w.as(&w.outsider).GetJSON(path).AssertNotFound()
	w.as(&w.outsider).PostJSON(path, body).AssertNotFound()
	w.as(&w.outsider).PatchJSON(w.taskPath(existing), body).AssertNotFound()
	w.as(&w.outsider).PatchJSON(w.taskPath(existing)+"/position", map[string]any{"status": "done", "position": 0}).AssertNotFound()
	w.as(&w.outsider).DeleteJSON(w.taskPath(existing)).AssertNotFound()

	// Viewers read the board and nothing more.
	w.as(&w.viewer).GetJSON(path).AssertOK().AssertJSONCount("tasks", 1).AssertJSONPath("tasks.0.title", "Write the spec")
	w.as(&w.viewer).PostJSON(path, body).AssertForbidden()
	w.as(&w.viewer).PatchJSON(w.taskPath(existing), body).AssertForbidden()
	w.as(&w.viewer).PatchJSON(w.taskPath(existing)+"/position", map[string]any{"status": "done", "position": 0}).AssertForbidden()
	w.as(&w.viewer).DeleteJSON(w.taskPath(existing)).AssertForbidden()
	client.AssertDatabaseCount("tasks", 1)

	for name, user := range map[string]*models.User{"editor": &w.editor, "owner": &w.owner, "admin": &w.admin} {
		t.Run(name, func(t *testing.T) {
			created := w.as(user).PostJSON(path, map[string]any{"title": name + " task"}).AssertCreated().
				AssertJSONPath("task.status", models.TaskStatusTodo).
				AssertJSONPath("task.source", models.TaskSourceManual).
				JSON[map[string]map[string]any]()
			id := itoa(int64(created["task"]["id"].(float64)))

			w.as(user).PatchJSON(path+"/"+id, map[string]any{"title": name + " task, edited", "status": "review"}).AssertOK().
				AssertJSONPath("task.status", "review")
			w.as(user).PatchJSON(path+"/"+id+"/position", map[string]any{"status": "done", "position": 0}).AssertOK().
				AssertJSONPath("task.status", "done")
			w.as(user).DeleteJSON(path + "/" + id).AssertNoContent()
		})
	}
	client.AssertDatabaseCount("tasks", 1)
	for _, action := range []string{"task.created", "task.updated", "task.moved", "task.deleted"} {
		client.AssertDatabaseHas("audit_logs", db.Values{"action": action})
	}

	// A task of another project is not reachable through this one.
	other := newWorkspace(t, client)
	foreign := other.task(t, "Not yours", models.TaskStatusTodo)
	w.as(&w.editor).PatchJSON(w.taskPath(foreign), body).AssertNotFound()
	w.as(&w.editor).DeleteJSON(w.taskPath(foreign)).AssertNotFound()
	w.as(&w.editor).PatchJSON(w.taskPath(foreign)+"/position", map[string]any{"status": "done", "position": 0}).AssertNotFound()
}

func TestOnlyOwnersAndAdminsConfigureTheGitHubRepository(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	path := w.base() + "/github-config"
	repo := map[string]any{"github_repo": "acme/atlas"}

	w.as(&w.outsider).PatchJSON(path, repo).AssertNotFound()
	w.as(&w.viewer).PatchJSON(path, repo).AssertForbidden()
	w.as(&w.editor).PatchJSON(path, repo).AssertForbidden()
	client.AssertDatabaseHas("projects", db.Values{"id": w.project.ID, "github_repo": nil})

	for _, user := range []*models.User{&w.owner, &w.admin} {
		w.as(user).PatchJSON(path, repo).AssertOK().AssertJSONPath("github_repo", "acme/atlas")
	}
	client.AssertDatabaseHas("projects", db.Values{"id": w.project.ID, "github_repo": "acme/atlas"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.github_repo_configured", "target_id": itoa(w.project.ID)})

	w.as(&w.editor).Get(w.base()).AssertOK().AssertInertia("Projects/Show").
		AssertProp("can.configureGitHub", false).AssertProp("project.github_repo", "acme/atlas")
	w.as(&w.owner).Get(w.base()).AssertOK().AssertProp("can.configureGitHub", true)

	// Clearing it leaves nothing to sync.
	w.as(&w.owner).PatchJSON(path, map[string]any{"github_repo": ""}).AssertOK().AssertJSONPath("github_repo", nil)
	client.AssertDatabaseHas("projects", db.Values{"id": w.project.ID, "github_repo": nil})
}

func TestEditorsAndUpTriggerAGitHubSync(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	queued := queuetest.New(client)
	path := w.base() + "/github-sync"

	// Nothing is configured yet.
	w.as(&w.editor).PostJSON(path, nil).AssertUnprocessable()
	queued.AssertNothingPushed()

	if err := actions.ConfigureProjectGitHubRepo(client.Context(), &w.owner, &w.project, "acme/atlas"); err != nil {
		t.Fatal(err)
	}
	w.as(&w.outsider).PostJSON(path, nil).AssertNotFound()
	w.as(&w.viewer).PostJSON(path, nil).AssertForbidden()
	queued.AssertNothingPushed()

	for _, user := range []*models.User{&w.editor, &w.owner, &w.admin} {
		w.as(user).PostJSON(path, nil).AssertAccepted()
	}
	queued.AssertPushedTimes[jobs.SyncGitHubTasks](3)
	queued.AssertPushed(func(job queuetest.Job[jobs.SyncGitHubTasks]) bool {
		return job.Job.ProjectID == w.project.ID && job.Job.ActorUserID == w.editor.ID
	})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.github_sync_requested", "target_id": itoa(w.project.ID)})
}

func TestTheGitHubRepositoryMustBeAnOwnerRepoSlug(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	path := w.base() + "/github-config"

	for _, repo := range []string{
		"acme", "acme/atlas/issues", "../atlas", "acme/..", "acme/.", "https://github.com/acme/atlas",
		"acme/atlas?x=1", "acme/at las", "api.github.com@evil.test/x", "acme/" + strings.Repeat("a", 200),
	} {
		w.as(&w.owner).PatchJSON(path, map[string]any{"github_repo": repo}).AssertUnprocessable()
	}
	client.AssertDatabaseHas("projects", db.Values{"id": w.project.ID, "github_repo": nil})

	w.as(&w.owner).PatchJSON(path, map[string]any{"github_repo": "  my-org.io/atlas_core-2  "}).AssertOK()
	client.AssertDatabaseHas("projects", db.Values{"id": w.project.ID, "github_repo": "my-org.io/atlas_core-2"})
}

func TestTasksMoveWithinAndAcrossColumns(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	a := w.task(t, "A", models.TaskStatusTodo)
	w.task(t, "B", models.TaskStatusTodo)
	c := w.task(t, "C", models.TaskStatusTodo)
	w.task(t, "X", models.TaskStatusInProgress)
	assertTitles(t, w.column(t, models.TaskStatusTodo), "A", "B", "C")
	move := func(task models.Task, status string, position int) {
		t.Helper()
		w.as(&w.editor).PatchJSON(w.taskPath(task)+"/position", map[string]any{"status": status, "position": position}).
			AssertOK().AssertJSONCount("tasks", 4)
	}

	// Within a column.
	move(c, models.TaskStatusTodo, 0)
	assertTitles(t, w.column(t, models.TaskStatusTodo), "C", "A", "B")
	move(c, models.TaskStatusTodo, 1)
	assertTitles(t, w.column(t, models.TaskStatusTodo), "A", "C", "B")

	// Across columns: both columns stay numbered without gaps.
	move(a, models.TaskStatusInProgress, 0)
	assertTitles(t, w.column(t, models.TaskStatusTodo), "C", "B")
	assertTitles(t, w.column(t, models.TaskStatusInProgress), "A", "X")

	// Out-of-range positions are clamped to the column.
	move(c, models.TaskStatusInProgress, 99)
	assertTitles(t, w.column(t, models.TaskStatusInProgress), "A", "X", "C")
	move(c, models.TaskStatusDone, -5)
	assertTitles(t, w.column(t, models.TaskStatusDone), "C")
	assertTitles(t, w.column(t, models.TaskStatusInProgress), "A", "X")
	assertTitles(t, w.column(t, models.TaskStatusTodo), "B")

	// Changing the status through an edit moves the card to the end of its new column.
	w.as(&w.editor).PatchJSON(w.taskPath(a), map[string]any{"title": "A", "status": models.TaskStatusTodo}).AssertOK()
	assertTitles(t, w.column(t, models.TaskStatusTodo), "B", "A")
	assertTitles(t, w.column(t, models.TaskStatusInProgress), "X")

	// Deleting closes the gap.
	w.as(&w.editor).DeleteJSON(w.taskPath(models.Task{ID: c.ID})).AssertNoContent()
	assertTitles(t, w.column(t, models.TaskStatusDone))
	b := w.task(t, "D", models.TaskStatusTodo)
	if b.Position != 2 {
		t.Fatalf("a new task should append at position 2, got %d", b.Position)
	}

	client.AssertDatabaseHas("audit_logs", db.Values{"action": "task.moved", "target_id": itoa(a.ID)})
	w.as(&w.editor).PatchJSON(w.taskPath(a)+"/position", map[string]any{"status": "archived", "position": 0}).AssertUnprocessable()
}

func TestTaskInputIsValidated(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	path := w.base() + "/tasks"
	doc := w.createDoc(t, "checkout-flow", nil)
	other := newWorkspace(t, client)
	foreignDoc := other.createDoc(t, "foreign-doc", nil)
	long := strings.Repeat("x", 201)

	for name, body := range map[string]map[string]any{
		"no title":         {"title": "  "},
		"long title":       {"title": long},
		"unknown status":   {"title": "T", "status": "archived"},
		"foreign document": {"title": "T", "linked_doc_id": foreignDoc.ID},
		"missing document": {"title": "T", "linked_doc_id": 999999},
		"outsider":         {"title": "T", "assignee_user_id": w.outsider.ID},
		"long node":        {"title": "T", "linked_node": long},
	} {
		t.Run(name, func(t *testing.T) {
			w.as(&w.editor).PostJSON(path, body).AssertUnprocessable()
		})
	}
	client.AssertDatabaseCount("tasks", 0)

	w.as(&w.editor).PostJSON(path, map[string]any{
		"title": "Index the orders table", "status": "backlog", "linked_doc_id": doc.ID,
		"linked_node": " Order ", "assignee_user_id": w.viewer.ID,
	}).AssertCreated().AssertJSONPath("task.linked_node", "Order")
	w.as(&w.editor).PostJSON(path, map[string]any{"title": "Admins can be assigned", "assignee_user_id": w.admin.ID}).AssertCreated()

	w.as(&w.viewer).GetJSON(path).AssertOK().
		AssertJSONPath("tasks.0.linked_doc_slug", "checkout-flow").
		AssertJSONPath("tasks.0.linked_doc_title", "Checkout flow").
		AssertJSONPath("tasks.0.assignee_name", w.viewer.Name)

	created, _ := db.SelectOne[models.Task](client.Context(), "select * from tasks where title = ?", "Index the orders table")
	w.as(&w.editor).PatchJSON(w.taskPath(created), map[string]any{"title": "T", "linked_doc_id": foreignDoc.ID}).AssertUnprocessable()
	client.AssertDatabaseHas("tasks", db.Values{"id": created.ID, "linked_doc_id": doc.ID})

	// Deleting the document unlinks the task rather than deleting it.
	if err := actions.DeleteDocument(client.Context(), &w.editor, &w.project, &doc); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("tasks", db.Values{"id": created.ID, "linked_doc_id": nil, "linked_node": "Order"})
}

func TestTaskAuthorsAreStampedByTheServer(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))

	w.as(&w.editor).PostJSON(w.base()+"/tasks", map[string]any{
		"title": "Forged", "created_by_name": "Mallory", "updated_by_name": "Mallory", "created_by_user_id": w.owner.ID,
		"source": models.TaskSourceGitHubPR, "external_number": 7, "external_url": "javascript:alert(1)", "position": 42,
	}).AssertCreated()

	task, _ := db.SelectOne[models.Task](client.Context(), "select * from tasks")
	if task.CreatedByName != w.editor.Name || task.UpdatedByName != w.editor.Name || task.CreatedByUserID != w.editor.ID {
		t.Fatalf("author was forged: %+v", task)
	}
	if task.Source != models.TaskSourceManual || task.ExternalNumber != nil || task.ExternalURL != nil || task.Position != 0 {
		t.Fatalf("client set server-owned fields: %+v", task)
	}
	if want := stampNow(client); !task.CreatedAt.UTC().Equal(want) {
		t.Fatalf("created_at = %v, want %v", task.CreatedAt, want)
	}

	client.Travel(time.Hour)
	w.as(&w.owner).PatchJSON(w.taskPath(task), map[string]any{"title": "Renamed", "updated_by_name": "Mallory"}).AssertOK()
	client.AssertDatabaseHas("tasks", db.Values{
		"id": task.ID, "title": "Renamed", "created_by_name": w.editor.Name, "updated_by_name": w.owner.Name, "updated_by_user_id": w.owner.ID,
	})
}

func TestTheWorkspacePageCarriesTheBoard(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.task(t, "Draft the ER", models.TaskStatusBacklog)

	w.as(&w.viewer).Get(w.base()).AssertOK().AssertInertia("Projects/Show").
		AssertSee("Draft the ER").
		AssertProp("can.configureGitHub", false).
		AssertProp("can.editContent", false)
}
