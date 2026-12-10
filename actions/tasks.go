package actions

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/policies"
)

const (
	maxTaskTitleChars       = 200
	maxTaskDescriptionChars = 20_000
	maxTaskNodeChars        = 200
)

// TaskInput is what a client may say about a task. Its source, GitHub link, position and
// authors are never part of it.
type TaskInput struct {
	Title          string
	Description    string
	Status         string
	LinkedDocID    *int64
	LinkedNode     *string
	AssigneeUserID *int64
}

// TaskView is a task with the names the board shows, loaded without a query per card.
type TaskView struct {
	models.Task
	LinkedDocSlug  *string `json:"linked_doc_slug"`
	LinkedDocTitle *string `json:"linked_doc_title"`
	AssigneeName   *string `json:"assignee_name"`
}

var errTaskNotFound = reject(http.StatusNotFound, "", "That task does not exist.")

func validTaskStatus(status string) bool { return slices.Contains(models.TaskStatuses, status) }

func validateTask(ctx context.Context, project *models.Project, input *TaskInput) error {
	input.Title = strings.TrimSpace(input.Title)
	input.Status = strings.TrimSpace(input.Status)
	if input.LinkedNode != nil {
		node := strings.TrimSpace(*input.LinkedNode)
		input.LinkedNode = &node
		if node == "" {
			input.LinkedNode = nil
		}
	}

	switch {
	case input.Title == "":
		return reject(http.StatusUnprocessableEntity, "title", "A task needs a title.")
	case utf8.RuneCountInString(input.Title) > maxTaskTitleChars:
		return reject(http.StatusUnprocessableEntity, "title", "Keep the title under 200 characters.")
	case utf8.RuneCountInString(input.Description) > maxTaskDescriptionChars:
		return reject(http.StatusUnprocessableEntity, "description", "Keep the description under 20000 characters.")
	case !validTaskStatus(input.Status):
		return reject(http.StatusUnprocessableEntity, "status", "Choose a status from "+strings.Join(models.TaskStatuses, ", ")+".")
	case input.LinkedNode != nil && utf8.RuneCountInString(*input.LinkedNode) > maxTaskNodeChars:
		return reject(http.StatusUnprocessableEntity, "linked_node", "Keep the linked node under 200 characters.")
	}

	if input.LinkedDocID != nil {
		exists, err := model.Query[models.Document]().Where("id", "=", *input.LinkedDocID).Where("project_id", "=", project.ID).Exists(ctx)
		if err != nil {
			return err
		}
		if !exists {
			return reject(http.StatusUnprocessableEntity, "linked_doc_id", "Link a document from this project.")
		}
	}
	if input.AssigneeUserID != nil {
		ok, err := canBeAssigned(ctx, project, *input.AssigneeUserID)
		if err != nil {
			return err
		}
		if !ok {
			return reject(http.StatusUnprocessableEntity, "assignee_user_id", "Assign the task to an active member of this project.")
		}
	}

	return nil
}

// canBeAssigned allows active project members and active administrators.
func canBeAssigned(ctx context.Context, project *models.Project, userID int64) (bool, error) {
	user, err := model.Query[models.User]().
		Where("id", "=", userID).
		Where("status", "=", models.StatusActive).
		WhereNull("suspended_at").
		First(ctx)
	if db.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if user.SystemRole == models.RoleAdmin {
		return true, nil
	}

	return model.Query[models.ProjectMember]().Where("project_id", "=", project.ID).Where("user_id", "=", userID).Exists(ctx)
}

// ListProjectTasks returns the board column by column, each in its saved order.
func ListProjectTasks(ctx context.Context, actor *models.User, project *models.Project) ([]TaskView, error) {
	if err := authorize(ctx, actor, policies.ViewTask(project)); err != nil {
		return nil, err
	}
	tasks, err := model.Query[models.Task]().
		Where("project_id", "=", project.ID).
		OrderBy("status").OrderBy("position").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	return taskViews(ctx, tasks)
}

func taskViews(ctx context.Context, tasks []models.Task) ([]TaskView, error) {
	var docIDs, userIDs []int64
	for _, task := range tasks {
		if task.LinkedDocID != nil {
			docIDs = append(docIDs, *task.LinkedDocID)
		}
		if task.AssigneeUserID != nil {
			userIDs = append(userIDs, *task.AssigneeUserID)
		}
	}

	docs := map[int64]models.Document{}
	if len(docIDs) > 0 {
		found, err := model.Query[models.Document]().WhereIn("id", docIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, doc := range found {
			docs[doc.ID] = doc
		}
	}
	users := map[int64]models.User{}
	if len(userIDs) > 0 {
		found, err := model.Query[models.User]().WhereIn("id", userIDs).Get(ctx)
		if err != nil {
			return nil, err
		}
		for _, user := range found {
			users[user.ID] = user
		}
	}

	views := make([]TaskView, 0, len(tasks))
	for _, task := range tasks {
		view := TaskView{Task: task}
		if task.LinkedDocID != nil {
			if doc, ok := docs[*task.LinkedDocID]; ok {
				view.LinkedDocSlug, view.LinkedDocTitle = &doc.Slug, &doc.Title
			}
		}
		if task.AssigneeUserID != nil {
			if user, ok := users[*task.AssigneeUserID]; ok {
				view.AssigneeName = &user.Name
			}
		}
		views = append(views, view)
	}

	return views, nil
}

// lockProjectBoard serializes Kanban board mutations for one project so concurrent column moves,
// creates, deletes, and GitHub syncs never deadlock on PostgreSQL row locks.
func lockProjectBoard(ctx context.Context, projectID int64) (models.Project, error) {
	return model.Query[models.Project]().LockForUpdate().Find(ctx, projectID)
}

// lockColumn returns the ids of a column's tasks in board order, locked for the caller's transaction.
func lockColumn(ctx context.Context, projectID int64, status string) ([]int64, error) {
	return model.Query[models.Task]().
		Where("project_id", "=", projectID).
		Where("status", "=", status).
		OrderBy("position").OrderBy("id").
		LockForUpdate().
		Pluck[int64](ctx, "id")
}

// renumber stores each task's index in ids as its position, leaving no gaps or duplicates.
// It writes through the table so moving a neighbour does not look like editing it.
func renumber(ctx context.Context, ids []int64) error {
	for position, id := range ids {
		if _, err := db.Table("tasks").WhereEq("id", id).Update(ctx, db.Values{"position": int64(position)}); err != nil {
			return err
		}
	}

	return nil
}

func compactColumn(ctx context.Context, projectID int64, status string) error {
	ids, err := lockColumn(ctx, projectID, status)
	if err != nil {
		return err
	}

	return renumber(ctx, ids)
}

func lockTask(ctx context.Context, project *models.Project, task *models.Task) (models.Task, error) {
	current, err := model.Query[models.Task]().LockForUpdate().Find(ctx, task.ID)
	if db.IsNotFound(err) || (err == nil && current.ProjectID != project.ID) {
		return models.Task{}, errTaskNotFound
	}

	return current, err
}

func recordTask(ctx context.Context, by stamp, action string, project *models.Project, task models.Task, extra map[string]any) error {
	meta := map[string]any{"project_id": project.ID, "status": task.Status, "source": task.Source, "actor_name": by.Name}
	for key, value := range extra {
		meta[key] = value
	}

	return Record(ctx, Entry{Actor: &by.UserID, Action: action, TargetType: "task", TargetID: idString(task.ID), Metadata: meta})
}

// CreateTask adds a manual task to the end of its column.
func CreateTask(ctx context.Context, actor *models.User, project *models.Project, input TaskInput) (models.Task, error) {
	if err := authorize(ctx, actor, policies.ManageTask(project)); err != nil {
		return models.Task{}, err
	}
	if strings.TrimSpace(input.Status) == "" {
		input.Status = models.TaskStatusTodo
	}
	if err := validateTask(ctx, project, &input); err != nil {
		return models.Task{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Task, error) {
		if _, err := lockProjectBoard(ctx, project.ID); err != nil {
			return models.Task{}, err
		}
		if _, err := lockColumn(ctx, project.ID, input.Status); err != nil {
			return models.Task{}, err
		}
		last, err := model.Query[models.Task]().Where("project_id", "=", project.ID).Where("status", "=", input.Status).Max[*int64](ctx, "position")
		if err != nil {
			return models.Task{}, err
		}
		position := int64(0)
		if last != nil {
			position = *last + 1
		}

		by := stampFor(ctx, actor, "")
		task := models.Task{
			ProjectID: project.ID, Title: input.Title, Description: input.Description, Status: input.Status,
			Source: models.TaskSourceManual, LinkedDocID: input.LinkedDocID, LinkedNode: input.LinkedNode,
			AssigneeUserID: input.AssigneeUserID, Position: position,
			CreatedByUserID: by.UserID, CreatedByName: by.Name, CreatedAt: by.At,
			UpdatedByUserID: by.UserID, UpdatedByName: by.Name, UpdatedAt: by.At,
		}
		if err := model.Create(ctx, &task); err != nil {
			return models.Task{}, err
		}

		return task, recordTask(ctx, by, "task.created", project, task, nil)
	})
}

// UpdateTask edits a task. A new status moves the card to the end of that column.
func UpdateTask(ctx context.Context, actor *models.User, project *models.Project, task *models.Task, input TaskInput) error {
	if err := authorize(ctx, actor, policies.ManageTask(project)); err != nil {
		return err
	}
	if task.ProjectID != project.ID {
		return errTaskNotFound
	}
	if strings.TrimSpace(input.Status) == "" {
		input.Status = task.Status
	}
	if err := validateTask(ctx, project, &input); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := lockProjectBoard(ctx, project.ID); err != nil {
			return err
		}
		current, err := lockTask(ctx, project, task)
		if err != nil {
			return err
		}
		by := stampFor(ctx, actor, "")
		values := db.Values{
			"title": input.Title, "description": input.Description, "linked_doc_id": input.LinkedDocID,
			"linked_node": input.LinkedNode, "assignee_user_id": input.AssigneeUserID,
			"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
		}
		from := current.Status
		if input.Status != from {
			dest, err := lockColumn(ctx, project.ID, input.Status)
			if err != nil {
				return err
			}
			values["status"] = input.Status
			values["position"] = int64(len(dest))
		}
		if err := model.Update(ctx, &current, values); err != nil {
			return err
		}
		if from != current.Status {
			if err := compactColumn(ctx, project.ID, from); err != nil {
				return err
			}
		}
		*task = current

		return recordTask(ctx, by, "task.updated", project, current, map[string]any{"from_status": from})
	})
}

// MoveTaskPosition drops a task at newPosition in the newStatus column, within its column or across
// columns, and returns the board as it now stands. Both columns stay numbered 0..n-1.
func MoveTaskPosition(ctx context.Context, actor *models.User, project *models.Project, task *models.Task, newStatus string, newPosition int64) ([]TaskView, error) {
	if err := authorize(ctx, actor, policies.ManageTask(project)); err != nil {
		return nil, err
	}
	if task.ProjectID != project.ID {
		return nil, errTaskNotFound
	}
	newStatus = strings.TrimSpace(newStatus)
	if !validTaskStatus(newStatus) {
		return nil, reject(http.StatusUnprocessableEntity, "status", "Choose a status from "+strings.Join(models.TaskStatuses, ", ")+".")
	}

	err := db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := lockProjectBoard(ctx, project.ID); err != nil {
			return err
		}
		current, err := lockTask(ctx, project, task)
		if err != nil {
			return err
		}
		source, err := lockColumn(ctx, project.ID, current.Status)
		if err != nil {
			return err
		}
		source = slices.DeleteFunc(source, func(id int64) bool { return id == current.ID })

		dest := source
		if newStatus != current.Status {
			if dest, err = lockColumn(ctx, project.ID, newStatus); err != nil {
				return err
			}
		}
		at := int(min(max(newPosition, 0), int64(len(dest))))
		dest = slices.Insert(dest, at, current.ID)

		from, fromPosition := current.Status, current.Position
		by := stampFor(ctx, actor, "")
		values := db.Values{
			"status": newStatus, "position": int64(at),
			"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
		}
		if err := model.Update(ctx, &current, values); err != nil {
			return err
		}
		if newStatus != from {
			if err := renumber(ctx, source); err != nil {
				return err
			}
		}
		if err := renumber(ctx, dest); err != nil {
			return err
		}
		*task = current

		return recordTask(ctx, by, "task.moved", project, current, map[string]any{
			"from_status": from, "from_position": fromPosition, "to_status": newStatus, "to_position": at,
		})
	})
	if err != nil {
		return nil, err
	}

	return ListProjectTasks(ctx, actor, project)
}

// DeleteTask removes a task and closes the gap it leaves in its column.
func DeleteTask(ctx context.Context, actor *models.User, project *models.Project, task *models.Task) error {
	if err := authorize(ctx, actor, policies.ManageTask(project)); err != nil {
		return err
	}
	if task.ProjectID != project.ID {
		return errTaskNotFound
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		if _, err := lockProjectBoard(ctx, project.ID); err != nil {
			return err
		}
		current, err := lockTask(ctx, project, task)
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &current); err != nil {
			return err
		}
		if err := compactColumn(ctx, project.ID, current.Status); err != nil {
			return err
		}

		return recordTask(ctx, stampFor(ctx, actor, ""), "task.deleted", project, current, nil)
	})
}
