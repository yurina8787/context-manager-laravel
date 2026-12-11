package actions

import (
	"context"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/authguard"
	"app/models"
	"app/policies"
)

type ProjectInput struct {
	Name        string
	Description *string
	AccentColor string
}

var (
	nonSlug     = regexp.MustCompile(`[^a-z0-9]+`)
	accentColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func slugify(name string) string {
	slug := strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if slug == "" {
		return "project"
	}

	return slug
}

func uniqueSlug(ctx context.Context, name string) (string, error) {
	base := slugify(name)
	slug := base
	for range 5 {
		taken, err := model.Query[models.Project]().Where("slug", "=", slug).Exists(ctx)
		if err != nil {
			return "", err
		}
		if !taken {
			return slug, nil
		}
		slug = base + "-" + hex.EncodeToString(randomBytes(2))
	}

	return slug, nil
}

func validateProject(input *ProjectInput) error {
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" {
		return reject(http.StatusUnprocessableEntity, "name", "A project needs a name.")
	}
	if input.AccentColor == "" {
		input.AccentColor = "#2563eb"
	}
	if !accentColor.MatchString(input.AccentColor) {
		return reject(http.StatusUnprocessableEntity, "accent_color", "Use a colour like #2563eb.")
	}

	return nil
}

// CreateProject creates a project and makes the creator its owner.
func CreateProject(ctx context.Context, actor *models.User, input ProjectInput) (models.Project, error) {
	if err := authorize(ctx, actor, policies.CreateProject()); err != nil {
		return models.Project{}, err
	}
	if err := validateProject(&input); err != nil {
		return models.Project{}, err
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.Project, error) {
		slug, err := uniqueSlug(ctx, input.Name)
		if err != nil {
			return models.Project{}, err
		}
		project := models.Project{Slug: slug, Name: input.Name, Description: input.Description, AccentColor: input.AccentColor}
		if err := model.Create(ctx, &project); err != nil {
			return models.Project{}, err
		}
		member := models.ProjectMember{ProjectID: project.ID, UserID: actor.ID, Role: models.ProjectOwner}
		if err := model.Create(ctx, &member); err != nil {
			return models.Project{}, err
		}

		return project, Record(ctx, Entry{Actor: &actor.ID, Action: "project.created", TargetType: "project", TargetID: idString(project.ID), Metadata: map[string]any{"slug": slug}})
	})
}

func UpdateProject(ctx context.Context, actor *models.User, project *models.Project, input ProjectInput) error {
	if err := authorize(ctx, actor, policies.ManageProject(project)); err != nil {
		return err
	}
	if err := validateProject(&input); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		values := db.Values{"name": input.Name, "description": input.Description, "accent_color": input.AccentColor}
		if err := model.Update(ctx, project, values); err != nil {
			return err
		}

		return Record(ctx, Entry{Actor: &actor.ID, Action: "project.updated", TargetType: "project", TargetID: idString(project.ID)})
	})
}

type MemberInput struct {
	Email string
	Role  string
}

func lockedOwners(ctx context.Context, projectID int64) ([]int64, error) {
	return model.Query[models.ProjectMember]().
		Where("project_id", "=", projectID).
		Where("role", "=", models.ProjectOwner).
		OrderBy("id").
		LockForUpdate().
		Pluck[int64](ctx, "user_id")
}

func AddProjectMember(ctx context.Context, actor *models.User, project *models.Project, input MemberInput) (models.ProjectMember, error) {
	if err := authorize(ctx, actor, policies.ManageProjectMembers(project)); err != nil {
		return models.ProjectMember{}, err
	}
	if !validProjectRole(input.Role) {
		return models.ProjectMember{}, reject(http.StatusUnprocessableEntity, "role", "Choose owner, editor or viewer.")
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.ProjectMember, error) {
		user, err := models.ActiveUsers().
			Where("email", "=", strings.ToLower(strings.TrimSpace(input.Email))).
			First(ctx)
		if err != nil {
			if db.IsNotFound(err) {
				return models.ProjectMember{}, reject(http.StatusUnprocessableEntity, "email", "No active user has that email address.")
			}

			return models.ProjectMember{}, err
		}

		member := models.ProjectMember{ProjectID: project.ID, UserID: user.ID, Role: input.Role}
		if err := model.Create(ctx, &member); err != nil {
			if db.IsUniqueViolation(err) {
				return models.ProjectMember{}, reject(http.StatusUnprocessableEntity, "email", "That user is already a member.")
			}

			return models.ProjectMember{}, err
		}

		return member, Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.member_added", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"user_id": user.ID, "role": member.Role},
		})
	})
}

// ChangeProjectMemberRole refuses to demote the project's last owner.
func ChangeProjectMemberRole(ctx context.Context, actor *models.User, project *models.Project, member *models.ProjectMember, role string) error {
	if err := authorize(ctx, actor, policies.ManageProjectMembers(project)); err != nil {
		return err
	}
	if !validProjectRole(role) {
		return reject(http.StatusUnprocessableEntity, "role", "Choose owner, editor or viewer.")
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := model.Query[models.ProjectMember]().LockForUpdate().Find(ctx, member.ID)
		if err != nil {
			return err
		}
		if current.ProjectID != project.ID {
			return reject(http.StatusNotFound, "", "That member does not belong to this project.")
		}
		if current.Role == models.ProjectOwner && role != models.ProjectOwner {
			if owners, err := lockedOwners(ctx, project.ID); err != nil {
				return err
			} else if len(owners) <= 1 {
				return reject(http.StatusUnprocessableEntity, "role", "A project needs at least one owner.")
			}
		}

		from := current.Role
		if err := model.Update(ctx, &current, db.Values{"role": role}); err != nil {
			return err
		}

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.member_role_changed", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"user_id": current.UserID, "from": from, "to": role},
		})
	})
}

// RemoveProjectMember refuses to remove the project's last owner.
func RemoveProjectMember(ctx context.Context, actor *models.User, project *models.Project, member *models.ProjectMember) error {
	if err := authorize(ctx, actor, policies.ManageProjectMembers(project)); err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		current, err := model.Query[models.ProjectMember]().LockForUpdate().Find(ctx, member.ID)
		if err != nil {
			return err
		}
		if current.ProjectID != project.ID {
			return reject(http.StatusNotFound, "", "That member does not belong to this project.")
		}
		if current.Role == models.ProjectOwner {
			if owners, err := lockedOwners(ctx, project.ID); err != nil {
				return err
			} else if len(owners) <= 1 {
				return reject(http.StatusUnprocessableEntity, "role", "A project needs at least one owner.")
			}
		}
		if _, err := model.Query[models.ProjectMember]().Where("id", "=", current.ID).Delete(ctx); err != nil {
			return err
		}

		return Record(ctx, Entry{
			Actor: &actor.ID, Action: "project.member_removed", TargetType: "project", TargetID: idString(project.ID),
			Metadata: map[string]any{"user_id": current.UserID, "role": current.Role},
		})
	})
}

var errProjectNotFound = reject(http.StatusNotFound, "", "That project does not exist.")

// ListViewableProjects lists every project for an administrator and a member's own projects otherwise.
func ListViewableProjects(ctx context.Context, actor *models.User) ([]models.Project, error) {
	if err := authorize(ctx, actor, policies.ListProjects()); err != nil {
		return nil, err
	}
	query := model.Query[models.Project]().OrderBy("name")
	if all, err := auth.Allows(ctx, actor, policies.ViewAllProjects()); err != nil {
		return nil, err
	} else if !all {
		ids, err := model.Query[models.ProjectMember]().Where("user_id", "=", actor.ID).Pluck[int64](ctx, "project_id")
		if err != nil || len(ids) == 0 {
			return []models.Project{}, err
		}
		query = query.WhereIn("id", ids)
	}

	return query.Get(ctx)
}

// FindTokenProject is how a token-authenticated caller (REST API or MCP) reaches a project: the
// token needs scope and must reach the project, and its owner must be able to see it. Anything
// else is a 404, whether or not the project exists.
func FindTokenProject(ctx context.Context, scope, slug string) (models.Project, error) {
	pat := authguard.PATFrom(ctx)
	if err := authguard.AuthorizePAT(ctx, pat, scope, 0); err != nil {
		return models.Project{}, err
	}
	project, err := findProject(ctx, models.CurrentUser(ctx), slug)
	if err != nil {
		return models.Project{}, err
	}

	return project, authguard.AuthorizePAT(ctx, pat, scope, project.ID)
}

func findProject(ctx context.Context, actor *models.User, slug string) (models.Project, error) {
	project, err := model.Query[models.Project]().Where("slug", "=", slug).First(ctx)
	if db.IsNotFound(err) {
		return models.Project{}, errProjectNotFound
	}
	if err != nil {
		return models.Project{}, err
	}
	if err := authorize(ctx, actor, policies.ViewProject(&project)); err != nil {
		return models.Project{}, err
	}

	return project, nil
}
