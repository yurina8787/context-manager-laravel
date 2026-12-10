package actions

import (
	"context"
	"net/http"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/policies"
)

type CommentInput struct {
	// AnchorNode ties the comment to one diagram node. Nil comments on the whole document.
	AnchorNode *string
	Body       string
	ViaPATName string
}

var errCommentNotFound = reject(http.StatusNotFound, "", "That comment does not exist.")

func validateComment(input *CommentInput) error {
	input.Body = strings.TrimSpace(input.Body)
	if input.Body == "" {
		return reject(http.StatusUnprocessableEntity, "body", "Write something first.")
	}
	if input.AnchorNode != nil {
		node := strings.TrimSpace(*input.AnchorNode)
		input.AnchorNode = &node
		if node == "" {
			input.AnchorNode = nil
		}
	}

	return nil
}

// lockComment loads the comment inside the caller's transaction and makes sure it belongs to the document.
func lockComment(ctx context.Context, project *models.Project, doc *models.Document, comment *models.DocumentComment) (models.DocumentComment, error) {
	current, err := model.Query[models.DocumentComment]().LockForUpdate().Find(ctx, comment.ID)
	if db.IsNotFound(err) || (err == nil && (current.ProjectID != project.ID || current.DocumentID != doc.ID)) {
		return models.DocumentComment{}, errCommentNotFound
	}

	return current, err
}

func ownsDocument(project *models.Project, doc *models.Document) error {
	if doc.ProjectID != project.ID {
		return errDocumentNotFound
	}

	return nil
}

func ListComments(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document) ([]models.DocumentComment, error) {
	if err := authorize(ctx, actor, policies.ViewComments(project)); err != nil {
		return nil, err
	}
	if err := ownsDocument(project, doc); err != nil {
		return nil, err
	}

	return model.Query[models.DocumentComment]().Where("document_id", "=", doc.ID).OrderBy("id").Get(ctx)
}

func CreateComment(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document, input CommentInput) (models.DocumentComment, error) {
	if err := authorize(ctx, actor, policies.CreateComment(project)); err != nil {
		return models.DocumentComment{}, err
	}
	if err := ownsDocument(project, doc); err != nil {
		return models.DocumentComment{}, err
	}
	if err := validateComment(&input); err != nil {
		return models.DocumentComment{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.DocumentComment, error) {
		by := stampFor(ctx, actor, input.ViaPATName)
		comment := models.DocumentComment{
			ProjectID: project.ID, DocumentID: doc.ID, AnchorNode: input.AnchorNode, Body: input.Body,
			CreatedByUserID: by.UserID, CreatedByName: by.Name, CreatedAt: by.At,
			UpdatedByUserID: by.UserID, UpdatedByName: by.Name, UpdatedAt: by.At,
		}
		if err := model.Create(ctx, &comment); err != nil {
			return models.DocumentComment{}, err
		}

		return comment, recordComment(ctx, actor, "comment.created", project, doc, comment)
	})
}

func recordComment(ctx context.Context, actor *models.User, action string, project *models.Project, doc *models.Document, comment models.DocumentComment) error {
	return Record(ctx, Entry{
		Actor: &actor.ID, Action: action, TargetType: "comment", TargetID: idString(comment.ID),
		Metadata: map[string]any{"project_id": project.ID, "document_id": doc.ID, "slug": doc.Slug},
	})
}

// UpdateComment edits the text of a comment. Its anchor never moves.
func UpdateComment(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document, comment *models.DocumentComment, input CommentInput) error {
	if err := authorize(ctx, actor, policies.UpdateComment(project, comment)); err != nil {
		return err
	}
	if err := ownsDocument(project, doc); err != nil {
		return err
	}
	if err := validateComment(&input); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := lockComment(ctx, project, doc, comment)
		if err != nil {
			return err
		}
		by := stampFor(ctx, actor, input.ViaPATName)
		values := db.Values{"body": input.Body, "updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At}
		if err := model.Update(ctx, &current, values); err != nil {
			return err
		}
		*comment = current

		return recordComment(ctx, actor, "comment.updated", project, doc, current)
	})
}

func DeleteComment(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document, comment *models.DocumentComment) error {
	if err := authorize(ctx, actor, policies.DeleteComment(project, comment)); err != nil {
		return err
	}
	if err := ownsDocument(project, doc); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := lockComment(ctx, project, doc, comment)
		if err != nil {
			return err
		}
		if err := model.Delete(ctx, &current); err != nil {
			return err
		}

		return recordComment(ctx, actor, "comment.deleted", project, doc, current)
	})
}

// ResolveComment marks a thread resolved or reopens it.
func ResolveComment(ctx context.Context, actor *models.User, project *models.Project, doc *models.Document, comment *models.DocumentComment, resolved bool) error {
	if err := authorize(ctx, actor, policies.ResolveComment(project)); err != nil {
		return err
	}
	if err := ownsDocument(project, doc); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := lockComment(ctx, project, doc, comment)
		if err != nil {
			return err
		}
		by := stampFor(ctx, actor, "")
		values := db.Values{
			"resolved_at": nil, "resolved_by_user_id": nil,
			"updated_by_user_id": by.UserID, "updated_by_name": by.Name, "updated_at": by.At,
		}
		action := "comment.reopened"
		if resolved {
			values["resolved_at"] = by.At
			values["resolved_by_user_id"] = actor.ID
			action = "comment.resolved"
		}
		if err := model.Update(ctx, &current, values); err != nil {
			return err
		}
		*comment = current

		return recordComment(ctx, actor, action, project, doc, current)
	})
}
