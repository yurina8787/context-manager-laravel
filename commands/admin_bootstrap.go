package commands

import (
	"context"
	"errors"
	"flag"

	"go.laravel.com/console"

	"app/actions"
)

// AdminBootstrap issues the first administrator's invitation link.
type AdminBootstrap struct {
	email string
}

func (*AdminBootstrap) Name() string { return "admin:bootstrap" }
func (*AdminBootstrap) Description() string {
	return "Issue a one-time invitation for the first administrator (only while none exists)"
}

func (c *AdminBootstrap) Flags(flags *flag.FlagSet) {
	flags.StringVar(&c.email, "email", "", "The `email` address of the first administrator")
}

func (c *AdminBootstrap) Run(ctx context.Context, out *console.Console) error {
	if c.email == "" {
		return errors.New("the --email option is required")
	}

	issued, err := actions.BootstrapAdmin(ctx, c.email)
	if err != nil {
		return err
	}

	out.Successf("Invitation issued for %s. It works once and expires at %s.", issued.Invitation.Email, issued.Invitation.ExpiresAt.Local().Format("2006-01-02 15:04 MST"))
	out.Line(issued.URL(ctx))

	return nil
}
