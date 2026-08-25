package notifier

import (
	"context"
	"log/slog"
	"time"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/notify"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
	"github.com/wtfbrubs/oci-announcements-notifier/internal/state"
)

type Runner struct {
	cfg    *config.Config
	state  *state.Store
	log    *slog.Logger
	dryRun bool
	fake   bool
}

func New(cfg *config.Config, st *state.Store, log *slog.Logger, dryRun, fake bool) *Runner {
	return &Runner{cfg: cfg, state: st, log: log, dryRun: dryRun, fake: fake}
}

func (r *Runner) Run(ctx context.Context) error {
	for _, t := range r.cfg.Tenancies {
		if err := r.runTenancy(ctx, t); err != nil {
			r.log.Error("tenancy failed", "tenancy", t.Name, "err", err)
			// don't abort — other tenancies are independent
		}
	}
	return nil
}

func (r *Runner) runTenancy(ctx context.Context, t config.Tenancy) error {
	log := r.log.With("tenancy", t.Name)

	sink, err := notify.Build(t, r.dryRun, log)
	if err != nil {
		return err
	}

	var all []ociclient.Announcement
	if r.fake {
		all = []ociclient.Announcement{fakeAnnouncement(t.Name)}
		log.Info("using fake announcement (skipping OCI API)")
	} else {
		oci, err := ociclient.New(t)
		if err != nil {
			return err
		}
		lookahead := time.Duration(r.cfg.LookaheadDays) * 24 * time.Hour
		all, err = oci.List(ctx, lookahead)
		if err != nil {
			return err
		}
	}

	typeAllow := toSet(t.AnnouncementTypes)
	var sent, skipped, filtered int

	for _, a := range all {
		if _, ok := typeAllow[a.Type]; !ok {
			filtered++
			continue
		}
		seen, err := r.state.Seen(t.Name, a.ID)
		if err != nil {
			log.Error("state.Seen failed", "id", a.ID, "err", err)
			continue
		}
		if seen {
			skipped++
			continue
		}
		if err := sink.Send(ctx, a); err != nil {
			log.Error("sink.Send failed", "sink", sink.Name(), "id", a.ID, "err", err)
			continue
		}
		if !r.dryRun {
			if err := r.state.Mark(t.Name, a.ID); err != nil {
				log.Error("state.Mark failed", "id", a.ID, "err", err)
			}
		}
		sent++
	}

	log.Info("tenancy done",
		"sink", sink.Name(),
		"total", len(all),
		"sent", sent,
		"skipped_seen", skipped,
		"filtered_type", filtered,
		"dry_run", r.dryRun,
	)
	return nil
}

func toSet(items []string) map[string]struct{} {
	m := make(map[string]struct{}, len(items))
	for _, i := range items {
		m[i] = struct{}{}
	}
	return m
}

func fakeAnnouncement(tenancy string) ociclient.Announcement {
	start := time.Now().Add(48 * time.Hour).UTC().Truncate(time.Minute)
	return ociclient.Announcement{
		ID:                    "ocid1.announcement.fake." + tenancy,
		Type:                  "PLANNED_CHANGE",
		ReferenceTicketNumber: "FAKE-0001",
		Summary:               "[FAKE] Maintenance test — safe to ignore",
		TimeOneTitle:          "Start Time",
		TimeOneValue:          start,
		TimeTwoTitle:          "End Time",
		TimeTwoValue:          start.Add(2 * time.Hour),
		Services:              []string{"Compute", "Block Storage"},
		AffectedRegions:       []string{"sa-vinhedo-1"},
		AnnouncementLevel:     "PLANNED_CHANGE",
		PlatformType:          "IAAS",
		LifecycleState:        "ACTIVE",
		TimeCreated:           time.Now().UTC(),
	}
}
