package adminauditlogs

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/policies"
)

type row struct {
	models.AuditLog
	Actor *string `json:"actor"`
}

func Index(r *web.Request) *web.Response {
	if err := auth.Authorize(r, policies.ViewAuditLogs()); err != nil {
		return web.Fail(err)
	}

	logs, err := model.Query[models.AuditLog]().OrderByDesc("id").Limit(200).Get(r)
	if err != nil {
		return web.Fail(err)
	}

	ids := []int64{}
	for _, entry := range logs {
		if entry.ActorUserID != nil {
			ids = append(ids, *entry.ActorUserID)
		}
	}
	emails := map[int64]string{}
	if len(ids) > 0 {
		users, err := model.Query[models.User]().WhereIn("id", ids).Get(r)
		if err != nil {
			return web.Fail(err)
		}
		for _, user := range users {
			emails[user.ID] = user.Email
		}
	}

	rows := make([]row, 0, len(logs))
	for _, entry := range logs {
		item := row{AuditLog: entry}
		if entry.ActorUserID != nil {
			if email, ok := emails[*entry.ActorUserID]; ok {
				item.Actor = &email
			}
		}
		rows = append(rows, item)
	}

	return inertia.Render("Admin/AuditLogs", inertia.Props{"logs": rows})
}
