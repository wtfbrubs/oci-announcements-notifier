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
// the notifier passes downstream (to Teams sender, state store, etc).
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

// List returns announcements whose TimeOneValue (start of maintenance window)
// falls between now and now+lookahead. Handles pagination transparently.
//
// The OCI ListAnnouncements API doesn't support server-side time filtering
// on TimeOneValue, so we page through everything active and filter client-side.
// Volume is tiny (dozens per tenancy at most) — safe.
func (c *Client) List(ctx context.Context, lookahead time.Duration) ([]Announcement, error) {
	now := time.Now().UTC()
	cutoff := now.Add(lookahead)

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
			if a.TimeOneValue.IsZero() {
				// No maintenance window — usually a general info/banner; skip.
				continue
			}
			if a.TimeOneValue.Before(now) || a.TimeOneValue.After(cutoff) {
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
