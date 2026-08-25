package ociclient

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/oracle/oci-go-sdk/v65/announcementsservice"
	"github.com/oracle/oci-go-sdk/v65/common"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
)

// Announcement is the trimmed, provider-agnostic view of an OCI announcement
// the notifier passes downstream (to Teams sender, etc).
type Announcement struct {
	ID                    string
	Type                  string
	ReferenceTicketNumber string
	Summary               string
	TimeOneTitle          string
	TimeOneValue          time.Time
	TimeTwoTitle          string
	TimeTwoValue          time.Time
	Services              []string
	AffectedRegions       []string
	AnnouncementLevel     string
	PlatformType          string
	LifecycleState        string
	TimeCreated           time.Time
}

type Client struct {
	tenancy config.Tenancy
	sdk     announcementsservice.AnnouncementClient
}

func New(t config.Tenancy) (*Client, error) {
	keyBytes, err := os.ReadFile(t.PrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("read private key %q: %w", t.PrivateKeyPath, err)
	}

	provider := common.NewRawConfigurationProvider(
		t.TenancyOCID,
		t.UserOCID,
		t.Region,
		t.Fingerprint,
		string(keyBytes),
		nil,
	)

	sdk, err := announcementsservice.NewAnnouncementClientWithConfigurationProvider(provider)
	if err != nil {
		return nil, fmt.Errorf("build announcements client: %w", err)
	}

	return &Client{tenancy: t, sdk: sdk}, nil
}

// List returns announcements that pass three client-side filters:
//   - TimeOneValue (start of maintenance window) is in [now, now+lookahead]
//   - TimeCreated  is in [now-lookback, now]
//   - LifecycleState is ACTIVE (enforced server-side)
//
// The lookback filter is what makes this app stateless: each cron run only
// looks at announcements created since the last run (plus a small overlap),
// so we don't need to persist "already-notified" IDs.
//
// The OCI ListAnnouncements API doesn't support server-side time filtering,
// so we page through everything active and filter client-side. Volume is tiny
// (a few dozen per tenancy at most).
func (c *Client) List(ctx context.Context, lookahead, lookback time.Duration) ([]Announcement, error) {
	now := time.Now().UTC()
	windowStart := now
	windowEnd := now.Add(lookahead)
	createdAfter := now.Add(-lookback)

	var out []Announcement
	var page *string

	for {
		req := announcementsservice.ListAnnouncementsRequest{
			CompartmentId:  common.String(c.tenancy.TenancyOCID),
			LifecycleState: announcementsservice.ListAnnouncementsLifecycleStateActive,
			Limit:          common.Int(100),
			Page:           page,
		}
		resp, err := c.sdk.ListAnnouncements(ctx, req)
		if err != nil {
			return nil, fmt.Errorf("list announcements: %w", err)
		}
		for _, s := range resp.Items {
			a := toAnnouncement(s)

			// Skip announcements without a maintenance window (banners, general info).
			if a.TimeOneValue.IsZero() {
				continue
			}
			// Skip if maintenance is outside our lookahead.
			if a.TimeOneValue.Before(windowStart) || a.TimeOneValue.After(windowEnd) {
				continue
			}
			// Skip if not created recently (this is the stateless dedup mechanism).
			if a.TimeCreated.Before(createdAfter) {
				continue
			}
			out = append(out, a)
		}
		if resp.OpcNextPage == nil || *resp.OpcNextPage == "" {
			break
		}
		page = resp.OpcNextPage
	}
	return out, nil
}

func toAnnouncement(s announcementsservice.AnnouncementSummary) Announcement {
	a := Announcement{
		Services:          s.Services,
		AffectedRegions:   s.AffectedRegions,
		AnnouncementLevel: string(s.AnnouncementType),
		PlatformType:      string(s.PlatformType),
		LifecycleState:    string(s.LifecycleState),
	}
	if s.Id != nil {
		a.ID = *s.Id
	}
	if s.Summary != nil {
		a.Summary = *s.Summary
	}
	if s.ReferenceTicketNumber != nil {
		a.ReferenceTicketNumber = *s.ReferenceTicketNumber
	}
	if s.TimeOneTitle != nil {
		a.TimeOneTitle = *s.TimeOneTitle
	}
	if s.TimeOneValue != nil {
		a.TimeOneValue = s.TimeOneValue.Time
	}
	if s.TimeTwoTitle != nil {
		a.TimeTwoTitle = *s.TimeTwoTitle
	}
	if s.TimeTwoValue != nil {
		a.TimeTwoValue = s.TimeTwoValue.Time
	}
	if s.TimeCreated != nil {
		a.TimeCreated = s.TimeCreated.Time
	}
	a.Type = string(s.AnnouncementType)
	return a
}
