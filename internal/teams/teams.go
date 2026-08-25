package teams

// Sender posts adaptive-card messages to a Microsoft Teams incoming webhook.
//
// TODO: implement MessageCard/AdaptiveCard payload + http POST.
// Skeleton only — filled in the next iteration.

import (
	"context"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
)

type Sender struct {
	webhookURL string
	tenancyLbl string
}

func New(webhookURL, tenancyLabel string) *Sender {
	return &Sender{webhookURL: webhookURL, tenancyLbl: tenancyLabel}
}

func (s *Sender) Send(ctx context.Context, a ociclient.Announcement) error {
	// TODO: build MessageCard/AdaptiveCard JSON and POST to s.webhookURL
	return nil
}
