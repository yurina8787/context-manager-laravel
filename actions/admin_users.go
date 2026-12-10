package actions

import (
	"context"
	"net/http"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/policies"
)

type UserChange struct {
	SystemRole *string
	Status     *string
}

func activeAdminsLocked(ctx context.Context) ([]int64, error) {
	return model.Query[models.User]().
		Where("system_role", "=", models.RoleAdmin).
		Where("status", "=", models.StatusActive).
		WhereNull("suspended_at").
		OrderBy("id").
		LockForUpdate().
		Pluck[int64](ctx, "id")
}

// UpdateUser approves, suspends or reactivates a user and changes their system role. The last
// active administrator can be neither demoted nor suspended.
func UpdateUser(ctx context.Context, actor *models.User, target models.User, change UserChange) (models.User, error) {
	if err := authorize(ctx, actor, policies.ManageUsers()); err != nil {
		return models.User{}, err
	}
	if change.SystemRole != nil && *change.SystemRole != models.RoleAdmin && *change.SystemRole != models.RoleMember {
		return models.User{}, reject(http.StatusUnprocessableEntity, "system_role", "Choose admin or member.")
	}
	if change.Status != nil && *change.Status != models.StatusActive && *change.Status != models.StatusSuspended {
		return models.User{}, reject(http.StatusUnprocessableEntity, "status", "Choose active or suspended.")
	}

	return db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		current, err := model.Query[models.User]().LockForUpdate().Find(ctx, target.ID)
		if err != nil {
			return models.User{}, err
		}

		old := current
		role, status := current.SystemRole, current.Status
		if change.SystemRole != nil {
			role = *change.SystemRole
		}
		if change.Status != nil {
			status = *change.Status
		}

		wasActiveAdmin := current.SystemRole == models.RoleAdmin && current.Status == models.StatusActive && current.SuspendedAt == nil
		if wasActiveAdmin && (role != models.RoleAdmin || status != models.StatusActive) {
			admins, err := activeAdminsLocked(ctx)
			if err != nil {
				return models.User{}, err
			}
			if len(admins) <= 1 {
				field := "system_role"
				if status != models.StatusActive {
					field = "status"
				}

				return models.User{}, reject(http.StatusUnprocessableEntity, field, "The last active administrator cannot be demoted or suspended.")
			}
		}

		values := db.Values{}
		if change.SystemRole != nil {
			values["system_role"] = role
		}
		if change.Status != nil {
			values["status"] = status
			switch {
			case status == models.StatusSuspended && current.Status != models.StatusSuspended:
				values["suspended_at"] = time.Now().UTC()
			case status == models.StatusActive:
				values["suspended_at"] = nil
			}
		}
		if len(values) > 0 {
			if err := model.Update(ctx, &current, values); err != nil {
				return models.User{}, err
			}
		}

		for _, entry := range userChangeEntries(actor, old, current) {
			if err := Record(ctx, entry); err != nil {
				return models.User{}, err
			}
		}

		return model.Find[models.User](ctx, current.ID)
	})
}

func userChangeEntries(actor *models.User, old, updated models.User) []Entry {
	entry := func(action string, meta map[string]any) Entry {
		return Entry{Actor: actorID(actor), Action: action, TargetType: "user", TargetID: idString(updated.ID), Metadata: meta}
	}

	var entries []Entry
	if old.SystemRole != updated.SystemRole {
		entries = append(entries, entry("user.role_changed", map[string]any{"from": old.SystemRole, "to": updated.SystemRole}))
	}
	switch {
	case old.Status == models.StatusPending && updated.Status == models.StatusActive:
		entries = append(entries, entry("user.approved", nil))
	case old.Status != models.StatusSuspended && updated.Status == models.StatusSuspended:
		entries = append(entries, entry("user.suspended", nil))
	case old.Status == models.StatusSuspended && updated.Status == models.StatusActive:
		entries = append(entries, entry("user.reactivated", nil))
	}

	return entries
}
