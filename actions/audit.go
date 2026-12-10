package actions

import (
	"context"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
)

// Entry describes one audit event. Audit logs are append-only.
type Entry struct {
	Actor      *int64
	Action     string
	TargetType string
	TargetID   string
	Metadata   map[string]any
}

func actorID(user *models.User) *int64 {
	if user == nil {
		return nil
	}

	return &user.ID
}

func idString(id int64) string { return strconv.FormatInt(id, 10) }

// Record appends an event inside the caller's transaction, so it commits or rolls back with the change.
func Record(ctx context.Context, entry Entry) error {
	if entry.Metadata == nil {
		entry.Metadata = map[string]any{}
	}

	row := models.AuditLog{
		ActorUserID: entry.Actor,
		Action:      entry.Action,
		TargetType:  entry.TargetType,
		TargetID:    entry.TargetID,
		Metadata:    db.NewJSON(entry.Metadata),
		CreatedAt:   time.Now().UTC(),
	}

	return model.Create(ctx, &row)
}

// RecordOutside appends an event that must survive a rollback, such as a rejection.
func RecordOutside(ctx context.Context, entry Entry) {
	_ = Record(db.Outside(ctx), entry)
}

// Source is where a request came from, recorded with security events.
type Source struct {
	IP        string
	UserAgent string
}

func SourceOf(r *web.Request) Source {
	return Source{IP: r.IP(), UserAgent: r.UserAgent()}
}

func (s Source) with(extra map[string]any) map[string]any {
	meta := map[string]any{"ip": s.IP, "user_agent": s.UserAgent}
	for key, value := range extra {
		meta[key] = value
	}

	return meta
}
