package feature_test

import (
	"strconv"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/actions"
	"app/models"
	"app/tests"
)

func (w workspace) comment(t *testing.T, doc models.Document, by *models.User, body string) models.DocumentComment {
	t.Helper()
	comment, err := actions.CreateComment(w.client.Context(), by, &w.project, &doc, actions.CommentInput{Body: body})
	if err != nil {
		t.Fatal(err)
	}

	return comment
}

func TestCommentsAnchorToADocumentOrADiagramNode(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	doc := w.createDoc(t, "checkout-flow", nil)
	path := w.base() + "/docs/checkout-flow/comments"
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))

	w.as(&w.viewer).PostJSON(path, map[string]any{"body": "Looks right to me"}).AssertCreated().AssertJSONPath("comment.anchor_node", nil)
	w.as(&w.viewer).PostJSON(path, map[string]any{"body": "Why a retry here?", "anchor_node": "state:Retrying"}).AssertCreated().AssertJSONPath("comment.anchor_node", "state:Retrying")
	w.as(&w.viewer).PostJSON(path, map[string]any{"body": "   "}).AssertUnprocessable()

	client.AssertDatabaseCount("document_comments", 2)
	client.AssertDatabaseHas("document_comments", db.Values{"document_id": doc.ID, "project_id": w.project.ID, "anchor_node": "state:Retrying"})
	w.as(&w.owner).GetJSON(path).AssertOK().AssertJSONCount("comments", 2)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "comment.created"})
}

func TestCommentAuthorsAndTimesAreStampedByTheServer(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	w.createDoc(t, "checkout-flow", nil)
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))

	w.as(&w.viewer).PostJSON(w.base()+"/docs/checkout-flow/comments", map[string]any{
		"body": "Hi", "created_by_name": "Mallory", "updated_by_name": "Mallory", "created_at": "2001-01-01T00:00:00Z", "created_by_user_id": w.owner.ID,
	}).AssertCreated()

	comment, _ := db.SelectOne[models.DocumentComment](client.Context(), "select * from document_comments")
	if comment.CreatedByName != w.viewer.Name || comment.UpdatedByName != w.viewer.Name || comment.CreatedByUserID != w.viewer.ID {
		t.Fatalf("author was forged: %+v", comment)
	}
	if want := stampNow(client); !comment.CreatedAt.UTC().Equal(want) || !comment.UpdatedAt.UTC().Equal(want) {
		t.Fatalf("times = %v / %v, want %v", comment.CreatedAt, comment.UpdatedAt, want)
	}
}

func TestCommentRolesAreEnforced(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	doc := w.createDoc(t, "checkout-flow", nil)
	path := w.base() + "/docs/checkout-flow/comments"
	other := w.comment(t, doc, &w.editor, "An editor's note")
	mine := w.comment(t, doc, &w.viewer, "My own note")
	id := func(c models.DocumentComment) string { return "/" + strconv.FormatInt(c.ID, 10) }

	// Outsiders see nothing.
	w.as(&w.outsider).GetJSON(path).AssertNotFound()
	w.as(&w.outsider).PostJSON(path, map[string]any{"body": "hi"}).AssertNotFound()
	w.as(&w.outsider).PatchJSON(path+id(mine), map[string]any{"body": "x"}).AssertNotFound()
	w.as(&w.outsider).DeleteJSON(path + id(mine)).AssertNotFound()

	// A viewer reads, posts, and edits or deletes only their own comment.
	w.as(&w.viewer).GetJSON(path).AssertOK().AssertJSONCount("comments", 2)
	w.as(&w.viewer).PatchJSON(path+id(mine), map[string]any{"body": "Edited"}).AssertOK().AssertJSONPath("comment.body", "Edited")
	client.AssertDatabaseHas("document_comments", db.Values{"id": mine.ID, "body": "Edited"})
	w.as(&w.viewer).PatchJSON(path+id(other), map[string]any{"body": "Hijack"}).AssertForbidden()
	w.as(&w.viewer).DeleteJSON(path + id(other)).AssertForbidden()
	w.as(&w.viewer).PostJSON(path+id(mine)+"/resolve", nil).AssertForbidden()
	client.AssertDatabaseHas("document_comments", db.Values{"id": other.ID, "body": "An editor's note"})
	client.AssertDatabaseHas("document_comments", db.Values{"id": mine.ID, "resolved_at": nil})

	w.as(&w.viewer).DeleteJSON(path + id(mine)).AssertNoContent()
	client.AssertDatabaseMissing("document_comments", db.Values{"id": mine.ID})
}

func TestEditorsOwnersAndAdminsResolveAndModerate(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	doc := w.createDoc(t, "checkout-flow", nil)
	path := w.base() + "/docs/checkout-flow/comments"

	for name, user := range map[string]*models.User{"editor": &w.editor, "owner": &w.owner, "admin": &w.admin} {
		t.Run(name, func(t *testing.T) {
			note := w.comment(t, doc, &w.viewer, name+" reviews this")
			client.Travel(time.Minute)

			w.as(user).PostJSON(path+"/"+strconv.FormatInt(note.ID, 10)+"/resolve", nil).AssertOK()
			resolved, _ := db.SelectOne[models.DocumentComment](client.Context(), "select * from document_comments where id = ?", note.ID)
			if resolved.ResolvedAt == nil || !resolved.ResolvedAt.UTC().Equal(stampNow(client)) || resolved.ResolvedByUserID == nil || *resolved.ResolvedByUserID != user.ID {
				t.Fatalf("resolution not recorded: %+v", resolved)
			}

			w.as(user).PostJSON(path+"/"+strconv.FormatInt(note.ID, 10)+"/resolve", map[string]any{"resolved": false}).AssertOK()
			client.AssertDatabaseHas("document_comments", db.Values{"id": note.ID, "resolved_at": nil, "resolved_by_user_id": nil})

			// Moderators can resolve and remove others' comments, but cannot rewrite another person's words.
			w.as(user).PatchJSON(path+"/"+strconv.FormatInt(note.ID, 10), map[string]any{"body": "Moderated"}).AssertForbidden()
			w.as(user).DeleteJSON(path + "/" + strconv.FormatInt(note.ID, 10)).AssertNoContent()
			client.AssertDatabaseMissing("document_comments", db.Values{"id": note.ID})
		})
	}
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "comment.resolved"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "comment.reopened"})
}

func TestACommentCannotBeReachedThroughAnotherDocument(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	first := w.createDoc(t, "first-doc", nil)
	w.createDoc(t, "second-doc", nil)
	note := w.comment(t, first, &w.viewer, "On the first")
	other := newWorkspace(t, client)
	other.createDoc(t, "first-doc", nil)

	id := "/" + strconv.FormatInt(note.ID, 10)
	w.as(&w.owner).PatchJSON(w.base()+"/docs/second-doc/comments"+id, map[string]any{"body": "x"}).AssertNotFound()
	w.as(&w.owner).DeleteJSON(w.base() + "/docs/second-doc/comments" + id).AssertNotFound()
	w.as(&w.owner).PostJSON(w.base()+"/docs/second-doc/comments"+id+"/resolve", nil).AssertNotFound()
	other.as(&other.owner).DeleteJSON(other.base() + "/docs/first-doc/comments" + id).AssertNotFound()
	client.AssertDatabaseHas("document_comments", db.Values{"id": note.ID})
}

func TestDeletingADocumentDeletesItsComments(t *testing.T) {
	client := tests.New(t)
	w := newWorkspace(t, client)
	doc := w.createDoc(t, "checkout-flow", nil)
	w.comment(t, doc, &w.viewer, "Gone soon")

	w.as(&w.editor).DeleteJSON(w.base() + "/docs/checkout-flow").AssertNoContent()
	client.AssertDatabaseEmpty("document_comments")
}
