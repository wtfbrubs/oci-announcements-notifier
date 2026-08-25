// Package notify defines the pluggable Sink interface for delivering
// announcements to external destinations (Teams, Discord, future: Slack, PagerDuty).
//
// Each backend lives in its own file: teams.go, discord.go, ...
// A factory (factory.go) builds the right Sink from the per-tenancy config.
package notify

import (
	"context"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
)

// Sink delivers a single announcement to some destination.
// Implementations must be safe for use by a single goroutine.
type Sink interface {
	// Name identifies the sink type for logging (e.g. "discord", "teams").
	Name() string
	// Send delivers the announcement or returns an error.
	Send(ctx context.Context, a ociclient.Announcement) error
}
