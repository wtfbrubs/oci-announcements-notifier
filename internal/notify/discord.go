package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
)

// Discord delivers announcements via a Discord incoming webhook using the
// embeds payload (rich formatting with color bar and fields).
type Discord struct {
	webhookURL string
	username   string
	tenancy    string
	client     *http.Client
}

func NewDiscord(webhookURL, username, tenancy string) *Discord {
	if username == "" {
		username = "OCI Announcements"
	}
	return &Discord{
		webhookURL: webhookURL,
		username:   username,
		tenancy:    tenancy,
		client:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (d *Discord) Name() string { return "discord" }

func (d *Discord) Send(ctx context.Context, a ociclient.Announcement) error {
	body, err := d.Render(a)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("post discord webhook: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("discord webhook %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (d *Discord) Render(a ociclient.Announcement) ([]byte, error) {
	payload := discordPayload{
		Username: d.username,
		Embeds: []discordEmbed{{
			Title:       fmt.Sprintf("OCI Announcement — %s", a.Type),
			Description: a.Summary,
			Color:       discordColor(a.Type),
			Fields:      discordFields(a, d.tenancy),
			Timestamp:   a.TimeCreated.Format(time.RFC3339),
			Footer:      &discordFooter{Text: fmt.Sprintf("Tenancy: %s", d.tenancy)},
		}},
	}
	return json.MarshalIndent(payload, "", "  ")
}

type discordPayload struct {
	Username string         `json:"username,omitempty"`
	Embeds   []discordEmbed `json:"embeds"`
}

type discordEmbed struct {
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color,omitempty"`
	Fields      []discordField `json:"fields,omitempty"`
	Timestamp   string         `json:"timestamp,omitempty"`
	Footer      *discordFooter `json:"footer,omitempty"`
}

type discordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline,omitempty"`
}

type discordFooter struct {
	Text string `json:"text"`
}

func discordFields(a ociclient.Announcement, tenancy string) []discordField {
	fields := []discordField{
		{Name: "Tenancy", Value: tenancy, Inline: true},
		{Name: "Tipo", Value: a.Type, Inline: true},
	}
	if a.ReferenceTicketNumber != "" {
		fields = append(fields, discordField{Name: "Ticket", Value: a.ReferenceTicketNumber, Inline: true})
	}
	if !a.TimeOneValue.IsZero() {
		fields = append(fields, discordField{
			Name:   firstNonEmpty(a.TimeOneTitle, "Início"),
			Value:  a.TimeOneValue.Format(time.RFC3339),
			Inline: true,
		})
	}
	if !a.TimeTwoValue.IsZero() {
		fields = append(fields, discordField{
			Name:   firstNonEmpty(a.TimeTwoTitle, "Fim"),
			Value:  a.TimeTwoValue.Format(time.RFC3339),
			Inline: true,
		})
	}
	if len(a.Services) > 0 {
		fields = append(fields, discordField{Name: "Serviços", Value: strings.Join(a.Services, ", ")})
	}
	if len(a.AffectedRegions) > 0 {
		fields = append(fields, discordField{Name: "Regiões", Value: strings.Join(a.AffectedRegions, ", ")})
	}
	return fields
}

// Discord expects colors as decimal integers (0xRRGGBB).
func discordColor(announcementType string) int {
	switch announcementType {
	case "EMERGENCY_CHANGE", "EMERGENCY_MAINTENANCE", "EMERGENCY_MAINTENANCE_COMPLETE", "EMERGENCY_MAINTENANCE_EXTENDED", "EMERGENCY_MAINTENANCE_RESCHEDULED":
		return 0xD13438 // red
	case "ACTION_REQUIRED", "ACTION_RECOMMENDED":
		return 0xF7630C // orange
	case "PLANNED_CHANGE", "PLANNED_CHANGE_EXTENDED", "PLANNED_CHANGE_RESCHEDULED":
		return 0x0078D4 // blue
	default:
		return 0x605E5C // gray
	}
}
