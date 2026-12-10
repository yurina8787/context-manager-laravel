package commands

import (
	"context"
	"errors"
	"flag"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/model"

	"app/actions"
	"app/models"
)

// AdminRecover issues a passkey recovery link from the server, for an administrator who lost every device.
type AdminRecover struct {
	email string
}

func (*AdminRecover) Name() string { return "admin:recover" }
func (*AdminRecover) Description() string {
	return "Issue a 30 minute, single-use passkey recovery link for a user"
}

func (c *AdminRecover) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.email, "email", "", "The `email` address of the user who lost their passkeys")
}

func (c *AdminRecover) Run(ctx context.Context, out *console.Console) error {
	if c.email == "" {
		return errors.New("the --email option is required")
	}

	email := strings.ToLower(strings.TrimSpace(c.email))
	user, err := model.Query[models.User]().Where("email", "=", email).First(ctx)
	if err != nil {
		return errors.New("no user has that email address")
	}

	issued, err := actions.IssueRecovery(ctx, nil, user)
	if err != nil {
		return err
	}

	out.Successf("Recovery link issued for %s. It works once and expires at %s. Opening it replaces all of their passkeys.", user.Email, issued.ExpiresAt.Local().Format("2006-01-02 15:04 MST"))
	out.Line(issued.URL(ctx))

	return nil
}
