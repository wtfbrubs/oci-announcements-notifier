package ociclient

// Client wraps the OCI Announcements Service SDK.
//
// TODO: implement using github.com/oracle/oci-go-sdk/v65/announcementsservice.
// Skeleton only — filled in the next iteration.

import (
	"context"
	"time"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/config"
)

type Announcement struct {
	ID                string
	Type              string
	ReferenceTicketID string
	Summary           string
	TimeOneTitle      string
	TimeOneValue      time.Time
	TimeTwoTitle      string
	TimeTwoValue      time.Time
	AffectedResources []string
	Services          []string
	Regions           []string
	URL               string
}

type Client struct {
	tenancy config.Tenancy
}

func New(t config.Tenancy) (*Client, error) {
	return &Client{tenancy: t}, nil
}

// List retrieves announcements whose timeOneValue falls between now and now+lookahead.
func (c *Client) List(ctx context.Context, lookahead time.Duration) ([]Announcement, error) {
	// TODO: implement with announcementsservice.NewAnnouncementClientWithConfigurationProvider
	return nil, nil
}
