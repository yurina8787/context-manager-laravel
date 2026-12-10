package actions

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/date"

	"app/models"
)

// FormatActorName is the name recorded for a write. A write made with a personal
// access token names the token too, so a person's AI agent is always visible.
func FormatActorName(user *models.User, viaPATName string) string {
	if via := strings.TrimSpace(viaPATName); via != "" {
		return fmt.Sprintf("%s (via %s)", user.Name, via)
	}

	return user.Name
}

// stamp is the author and time the server writes on a row. Clients never supply either.
type stamp struct {
	UserID int64
	Name   string
	At     time.Time
}

func stampFor(ctx context.Context, actor *models.User, viaPATName string) stamp {
	// Databases keep microseconds, so stamping with more would make a returned row differ from a stored one.
	return stamp{UserID: actor.ID, Name: FormatActorName(actor, viaPATName), At: date.Now(ctx).UTC().Truncate(time.Microsecond)}
}
