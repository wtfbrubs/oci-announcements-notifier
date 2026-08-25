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

// Teams delivers announcements via Microsoft Teams incoming webhook using the
// legacy MessageCard format (still accepted by both Connectors and Workflows).
type Teams struct {
	webhookURL string
	tenancy    string
	client     *http.Client
}

func NewTeams(webhookURL, tenancy string) *Teams {
	return &Teams{
		webhookURL: webhookURL,
		tenancy:    tenancy,
		client:     &http.Client{Timeout: 15 * time.Second},
	}
}

func (t *Teams) Name() string { return "teams" }

func (t *Teams) Send(ctx context.Context, a ociclient.Announcement) error {
	body, err := t.Render(a)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := t.client.Do(req)
	if err != nil {
		return fmt.Errorf("post teams webhook: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("teams webhook %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (t *Teams) Render(a ociclient.Announcement) ([]byte, error) {
	card := teamsMessageCard{
		Type:       "MessageCard",
		Context:    "https://schema.org/extensions",
		ThemeColor: teamsThemeColor(a.Type),
		Summary:    fmt.Sprintf("[OCI/%s] %s", t.tenancy, a.Summary),
		Title:      fmt.Sprintf("OCI Announcement — %s", a.Type),
		Sections: []teamsSection{{
			ActivityTitle:    a.Summary,
			ActivitySubtitle: fmt.Sprintf("Tenancy: **%s**", t.tenancy),
			Facts:            teamsFacts(a, t.tenancy),
			Markdown:         true,
		}},
	}
	return json.MarshalIndent(card, "", "  ")
}

type teamsMessageCard struct {
	Type       string         `json:"@type"`
	Context    string         `json:"@context"`
	ThemeColor string         `json:"themeColor"`
	Summary    string         `json:"summary"`
	Title      string         `json:"title"`
	Sections   []teamsSection `json:"sections"`
}

type teamsSection struct {
	ActivityTitle    string      `json:"activityTitle,omitempty"`
	ActivitySubtitle string      `json:"activitySubtitle,omitempty"`
	Facts            []teamsFact `json:"facts,omitempty"`
	Markdown         bool        `json:"markdown"`
}

type teamsFact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func teamsFacts(a ociclient.Announcement, tenancy string) []teamsFact {
	facts := []teamsFact{
		{Name: "Tenancy", Value: tenancy},
		{Name: "Tipo", Value: a.Type},
	}
	if a.ReferenceTicketNumber != "" {
		facts = append(facts, teamsFact{Name: "Ticket", Value: a.ReferenceTicketNumber})
	}
	if !a.TimeOneValue.IsZero() {
		facts = append(facts, teamsFact{Name: firstNonEmpty(a.TimeOneTitle, "Início"), Value: a.TimeOneValue.Format(time.RFC3339)})
	}
	if !a.TimeTwoValue.IsZero() {
		facts = append(facts, teamsFact{Name: firstNonEmpty(a.TimeTwoTitle, "Fim"), Value: a.TimeTwoValue.Format(time.RFC3339)})
	}
	if len(a.Services) > 0 {
		facts = append(facts, teamsFact{Name: "Serviços", Value: strings.Join(a.Services, ", ")})
	}
	if len(a.AffectedRegions) > 0 {
		facts = append(facts, teamsFact{Name: "Regiões", Value: strings.Join(a.AffectedRegions, ", ")})
	}
	return facts
}

func teamsThemeColor(announcementType string) string {
	switch announcementType {
	case "EMERGENCY_CHANGE", "EMERGENCY_MAINTENANCE", "EMERGENCY_MAINTENANCE_COMPLETE", "EMERGENCY_MAINTENANCE_EXTENDED", "EMERGENCY_MAINTENANCE_RESCHEDULED":
		return "D13438"
	case "ACTION_REQUIRED", "ACTION_RECOMMENDED":
		return "F7630C"
	case "PLANNED_CHANGE", "PLANNED_CHANGE_EXTENDED", "PLANNED_CHANGE_RESCHEDULED":
		return "0078D4"
	default:
		return "605E5C"
	}
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
