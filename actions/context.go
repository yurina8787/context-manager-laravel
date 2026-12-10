package actions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"go.laravel.com/auth"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/authguard"
	"app/models"
	"app/policies"
)

type UpsertDocumentInput struct {
	ProjectSlug string
	Slug        string
	Title       string
	Body        string
}

func ListProjects(ctx context.Context) ([]models.Project, error) {
	if err := auth.Authorize(ctx, policies.ListProjects()); err != nil {
		return nil, err
	}

	user := models.CurrentUser(ctx)
	pat := authguard.CurrentToken(ctx)

	var allowedIDs []int64
	restricted := false

	if !user.IsAdmin() {
		restricted = true
		memberIDs, err := db.Table("project_members").
			WhereEq("user_id", user.ID).
			OrderBy("project_id").
			Pluck[int64](ctx, "project_id")
		if err != nil {
			return nil, fmt.Errorf("load member project IDs: %w", err)
		}
		allowedIDs = memberIDs
	}

	if pat != nil && len(pat.ProjectIDs.V) > 0 {
		if !restricted {
			restricted = true
			allowedIDs = slices.Clone(pat.ProjectIDs.V)
		} else {
			allowedIDs = intersectIDs(allowedIDs, pat.ProjectIDs.V)
		}
	}

	query := model.Query[models.Project]().OrderBy("id")
	if restricted {
		if len(allowedIDs) == 0 {
			return []models.Project{}, nil
		}
		query = query.WhereIn("id", allowedIDs)
	}

	projects, err := query.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("list projects: %w", err)
	}

	return projects, nil
}

func UpsertDocument(ctx context.Context, input UpsertDocumentInput) (models.Document, error) {
	project, err := model.Query[models.Project]().
		WhereEq("slug", input.ProjectSlug).
		First(ctx)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return models.Document{}, fmt.Errorf("project %q not found: %w", input.ProjectSlug, err)
		}

		return models.Document{}, fmt.Errorf("lookup project: %w", err)
	}

	if err := auth.Authorize(ctx, policies.UpsertDocument(&project)); err != nil {
		return models.Document{}, err
	}

	user := models.CurrentUser(ctx)
	actorName := user.Name
	if pat := authguard.CurrentToken(ctx); pat != nil {
		actorName = fmt.Sprintf("%s (via %s)", user.Name, pat.Name)
	}

	existing, err := model.Query[models.Document]().
		WhereEq("project_id", project.ID).
		WhereEq("slug", input.Slug).
		First(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return models.Document{}, fmt.Errorf("lookup document: %w", err)
	}

	if errors.Is(err, sql.ErrNoRows) {
		doc := models.Document{
			ProjectID:       project.ID,
			Slug:            input.Slug,
			Title:           input.Title,
			Body:            input.Body,
			UpdatedByUserID: user.ID,
			UpdatedByName:   actorName,
		}
		if err := model.Create(ctx, &doc); err != nil {
			return models.Document{}, fmt.Errorf("create document: %w", err)
		}

		return doc, nil
	}

	err = model.Update(ctx, &existing, db.Values{
		"title":              input.Title,
		"body":               input.Body,
		"updated_by_user_id": user.ID,
		"updated_by_name":    actorName,
	})
	if err != nil {
		return models.Document{}, fmt.Errorf("update document: %w", err)
	}

	return existing, nil
}

func intersectIDs(a, b []int64) []int64 {
	var out []int64
	for _, id := range a {
		if slices.Contains(b, id) {
			out = append(out, id)
		}
	}

	return out
}
