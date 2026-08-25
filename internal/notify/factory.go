package notify

import (
	"fmt"
	"log/slog"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
)

// Build returns the configured Sink for a tenancy, optionally wrapped in a
// dry-run decorator that logs payloads instead of sending them.
func Build(t config.Tenancy, dryRun bool, log *slog.Logger) (Sink, error) {
	var s Sink
	switch t.Notifier.Type {
	case "discord":
		s = NewDiscord(t.Notifier.WebhookURL, t.Notifier.Username, t.Name)
	case "teams":
		s = NewTeams(t.Notifier.WebhookURL, t.Name)
	default:
		return nil, fmt.Errorf("tenancy %q: unknown notifier type %q (want: discord|teams)", t.Name, t.Notifier.Type)
	}
	if dryRun {
		s = NewDryRun(s, t.Name, log)
	}
	return s, nil
}
