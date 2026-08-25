package notify

import (
	"context"
	"log/slog"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
)

// dryRun wraps another Sink and logs the payload it would send instead of sending.
// Useful for validating configuration and rendering in production without spamming
// a real channel.
type dryRun struct {
	inner   Sink
	tenancy string
	log     *slog.Logger
}

func NewDryRun(inner Sink, tenancy string, log *slog.Logger) Sink {
	return &dryRun{inner: inner, tenancy: tenancy, log: log}
}

func (d *dryRun) Name() string { return d.inner.Name() + "+dryrun" }

func (d *dryRun) Send(ctx context.Context, a ociclient.Announcement) error {
	// Ask the inner sink for its rendered payload if it exposes Render;
	// otherwise just log the announcement metadata.
	if r, ok := d.inner.(rendered); ok {
		payload, err := r.Render(a)
		if err != nil {
			return err
		}
		d.log.Info("dry-run: would deliver",
			"sink", d.inner.Name(),
			"tenancy", d.tenancy,
			"announcement_id", a.ID,
			"payload", string(payload),
		)
		return nil
	}
	d.log.Info("dry-run: would deliver",
		"sink", d.inner.Name(),
		"tenancy", d.tenancy,
		"announcement_id", a.ID,
		"summary", a.Summary,
		"type", a.Type,
	)
	return nil
}

// rendered is implemented by sinks that can produce their wire payload as bytes
// without actually sending. Used by the dry-run wrapper.
type rendered interface {
	Render(a ociclient.Announcement) ([]byte, error)
}
