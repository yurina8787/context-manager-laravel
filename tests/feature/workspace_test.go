package feature_test

import (
	"testing"
	"time"

	"go.laravel.com/laraveltest"

	"app/actions"
	"app/database/factories"
	"app/models"
)

// workspace is one project with a user in each role and one outsider.
type workspace struct {
	client   *laraveltest.Client
	project  models.Project
	owner    models.User
	editor   models.User
	viewer   models.User
	outsider models.User
	admin    models.User
}

func newWorkspace(t *testing.T, client *laraveltest.Client) workspace {
	t.Helper()
	w := workspace{
		client:   client,
		owner:    client.Create(factories.User),
		editor:   client.Create(factories.User),
		viewer:   client.Create(factories.User),
		outsider: client.Create(factories.User),
		admin:    newAdmin(t, client),
	}
	project, err := actions.CreateProject(client.Context(), &w.owner, actions.ProjectInput{Name: "Atlas"})
	if err != nil {
		t.Fatal(err)
	}
	w.project = project
	for user, role := range map[*models.User]string{&w.editor: models.ProjectEditor, &w.viewer: models.ProjectViewer} {
		if _, err := actions.AddProjectMember(client.Context(), &w.owner, &w.project, actions.MemberInput{Email: user.Email, Role: role}); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

func (w workspace) base() string { return "/projects/" + w.project.Slug }

func (w workspace) as(user *models.User) *laraveltest.Client { return w.client.ActingAs(user) }

// factBody is a valid formal document request.
func factBody(slug string, extra map[string]any) map[string]any {
	body := map[string]any{
		"slug": slug, "title": "Checkout flow", "summary": "How checkout works", "category": "spec", "status": "active",
		"format": "markdown", "tags": []string{"payments"}, "evidence": []string{"file:src/checkout.go"}, "body": "# Checkout\n",
	}
	for key, value := range extra {
		body[key] = value
	}

	return body
}

func (w workspace) createDoc(t *testing.T, slug string, extra map[string]any) models.Document {
	t.Helper()
	result, err := actions.UpsertDocument(w.client.Context(), &w.editor, &w.project, docInput(slug, extra))
	if err != nil {
		t.Fatal(err)
	}

	return result.Document
}

func docInput(slug string, extra map[string]any) actions.DocumentInput {
	body := factBody(slug, extra)
	input := actions.DocumentInput{
		Slug: slug, Title: body["title"].(string), Summary: body["summary"].(string), Category: body["category"].(string),
		Status: body["status"].(string), Format: body["format"].(string), Tags: body["tags"].([]string),
		Evidence: body["evidence"].([]string), Body: body["body"].(string),
	}
	if ts, ok := body["expectedUpdatedAt"].(time.Time); ok {
		input.ExpectedUpdatedAt = &ts
	}

	return input
}

// stampNow is the application's clock as the database keeps it, to the microsecond.
func stampNow(client *laraveltest.Client) time.Time {
	return client.Now().UTC().Truncate(time.Microsecond)
}
