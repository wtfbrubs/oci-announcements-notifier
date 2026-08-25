package notifier

// Orchestrates a single run across all configured tenancies:
// for each tenancy → list announcements → filter → dedup via state → send to Teams.
// Skeleton only — filled in the next iteration.

import (
	"context"
	"log/slog"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/state"
)

type Runner struct {
	cfg   *config.Config
	state *state.Store
	log   *slog.Logger
}

func New(cfg *config.Config, st *state.Store, log *slog.Logger) *Runner {
	return &Runner{cfg: cfg, state: st, log: log}
}

func (r *Runner) Run(ctx context.Context) error {
	for _, t := range r.cfg.Tenancies {
		if err := r.runTenancy(ctx, t); err != nil {
			r.log.Error("tenancy run failed", "tenancy", t.Name, "err", err)
			// don't abort — keep going with the other tenancies
		}
	}
	return nil
}

func (r *Runner) runTenancy(ctx context.Context, t config.Tenancy) error {
	// TODO: ociclient.New(t) → List → filter by AnnouncementTypes →
	//       for each: if !state.Seen → teams.Send → state.Mark
	r.log.Info("processed tenancy", "name", t.Name)
	return nil
}
