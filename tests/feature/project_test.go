package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"app/actions"
	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestCreatingAProjectMakesTheCreatorItsOwner(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).PostJSON("/projects", map[string]any{"name": "Context Atlas"}).AssertRedirect("/projects/context-atlas")

	client.AssertDatabaseHas("project_members", db.Values{"user_id": user.ID, "role": "owner"})
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.created"})
	client.ActingAs(&user).Get("/projects").AssertOK().AssertInertia("Projects/Index").AssertSee("Context Atlas")
}

func TestProjectSlugsStayUnique(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)

	client.ActingAs(&user).PostJSON("/projects", map[string]any{"name": "Atlas"}).AssertRedirect("/projects/atlas")
	client.ActingAs(&user).PostJSON("/projects", map[string]any{"name": "Atlas"}).AssertSuccessful()
	client.AssertDatabaseCount("projects", 2)
}

func TestTheProjectListShowsOnlyYourProjectsUnlessYouAreAnAdmin(t *testing.T) {
	client := tests.New(t)
	ada := client.Create(factories.User)
	bob := client.Create(factories.User)
	admin := newAdmin(t, client)
	client.ActingAs(&ada).PostJSON("/projects", map[string]any{"name": "Adas Secret"})
	client.ActingAs(&bob).PostJSON("/projects", map[string]any{"name": "Bobs Plan"})

	client.ActingAs(&bob).Get("/projects").AssertSee("Bobs Plan").AssertDontSee("Adas Secret")
	client.ActingAs(&admin).Get("/projects").AssertSee("Bobs Plan").AssertSee("Adas Secret")
}

func TestTheLastOwnerOfAProjectCannotBeRemovedOrDemoted(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	project, err := actions.CreateProject(client.Context(), &owner, actions.ProjectInput{Name: "Atlas"})
	if err != nil {
		t.Fatal(err)
	}
	base := "/projects/" + project.Slug
	ownerMember, _ := db.SelectOne[models.ProjectMember](client.Context(), "select * from project_members where user_id = ?", owner.ID)

	client.ActingAs(&owner).DeleteJSON(base + "/members/" + itoa(ownerMember.ID)).AssertUnprocessable()
	client.ActingAs(&owner).PatchJSON(base+"/members/"+itoa(ownerMember.ID), map[string]any{"role": "editor"}).AssertUnprocessable()
	client.AssertDatabaseHas("project_members", db.Values{"id": ownerMember.ID, "role": "owner"})

	// Once a second owner exists the first may leave.
	client.ActingAs(&owner).PostJSON(base+"/members", map[string]any{"email": other.Email, "role": "owner"}).AssertSuccessful()
	client.ActingAs(&owner).DeleteJSON(base + "/members/" + itoa(ownerMember.ID)).AssertSuccessful()
	client.AssertDatabaseCount("project_members", 1)
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.member_removed"})

	otherMember, _ := db.SelectOne[models.ProjectMember](client.Context(), "select * from project_members where user_id = ?", other.ID)
	client.ActingAs(&other).DeleteJSON(base + "/members/" + itoa(otherMember.ID)).AssertUnprocessable()
}

func TestMembersAreAddedByEmailAndOnlyIfActive(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	pending := client.Create(factories.User.State(factories.Pending))
	member := client.Create(factories.User)
	project, _ := actions.CreateProject(client.Context(), &owner, actions.ProjectInput{Name: "Atlas"})
	path := "/projects/" + project.Slug + "/members"

	client.ActingAs(&owner).PostJSON(path, map[string]any{"email": "nobody@example.com", "role": "viewer"}).AssertUnprocessable()
	client.ActingAs(&owner).PostJSON(path, map[string]any{"email": pending.Email, "role": "viewer"}).AssertUnprocessable()
	client.ActingAs(&owner).PostJSON(path, map[string]any{"email": member.Email, "role": "boss"}).AssertUnprocessable()
	client.ActingAs(&owner).PostJSON(path, map[string]any{"email": member.Email, "role": "viewer"}).AssertSuccessful()
	client.ActingAs(&owner).PostJSON(path, map[string]any{"email": member.Email, "role": "editor"}).AssertUnprocessable() // already a member
	client.AssertDatabaseHas("audit_logs", db.Values{"action": "project.member_added"})
}

func TestAProjectMembershipOfAnotherProjectCannotBeTouched(t *testing.T) {
	client := tests.New(t)
	owner := client.Create(factories.User)
	other := client.Create(factories.User)
	mine, _ := actions.CreateProject(client.Context(), &owner, actions.ProjectInput{Name: "Mine"})
	theirs, _ := actions.CreateProject(client.Context(), &other, actions.ProjectInput{Name: "Theirs"})
	theirMember, _ := db.SelectOne[models.ProjectMember](client.Context(), "select * from project_members where project_id = ?", theirs.ID)

	client.ActingAs(&owner).DeleteJSON("/projects/" + mine.Slug + "/members/" + itoa(theirMember.ID)).AssertNotFound()
	client.AssertDatabaseHas("project_members", db.Values{"id": theirMember.ID})
}
