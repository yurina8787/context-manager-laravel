package jobs

import (
	"context"

	"app/actions"
)

// PruneSimulations deletes proposals that passed their 24 hours.
type PruneSimulations struct{}

func (PruneSimulations) JobName() string { return "simulations.prune" }

func (PruneSimulations) Handle(ctx context.Context) error {
	_, err := actions.PruneExpiredSimulations(ctx)

	return err
}
