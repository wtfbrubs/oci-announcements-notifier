package teams

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/wtfbrubs/oci-announcements-notifier/internal/ociclient"
)

// Sender posts messages to a Microsoft Teams incoming webhook.
// Uses the legacy MessageCard format — still supported by every Teams webhook
// integration (Connectors and Workflows) and simpler than AdaptiveCard for
// text-heavy content.
type Sender struct {
	webhookURL string
	tenancyLbl string
	client     *http.Client
	dryRun     bool
	log        *slog.Logger
}

func New(webhookURL, tenancyLabel string, dryRun bool, log *slog.Logger) *Sender {
	return &Sender{
		webhookURL: webhookURL,
		tenancyLbl: tenancyLabel,
		dryRun:     dryRun,
		log:        log,
		client:     &http.Client{Timeout: 15 * time.Second},
	}
}

type messageCard struct {
	Type       string    `json:"@type"`
	Context    string    `json:"@context"`
	ThemeColor string    `json:"themeColor"`
	Summary    string    `json:"summary"`
	Title      string    `json:"title"`
	Sections   []section `json:"sections"`
}

type section struct {
	ActivityTitle    string `json:"activityTitle,omitempty"`
	ActivitySubtitle string `json:"activitySubtitle,omitempty"`
	Text             string `json:"text,omitempty"`
	Facts            []fact `json:"facts,omitempty"`
	Markdown         bool   `json:"markdown"`
}

type fact struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

func (s *Sender) Send(ctx context.Context, a ociclient.Announcement) error {
	payload := s.buildCard(a)

	body, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal card: %w", err)
	}

	if s.dryRun {
		s.log.Info("dry-run: would POST to Teams",
			"tenancy", s.tenancyLbl,
			"announcement_id", a.ID,
			"webhook_host", hostOf(s.webhookURL),
			"payload", string(body),
		)
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("post webhook: %w", err)
	}
	defer resp.Body.Close()

	// Teams webhooks return 200 with body "1" on success.
	if resp.StatusCode >= 300 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("teams webhook %d: %s", resp.StatusCode, string(respBody))
	}
	return nil
}

func (s *Sender) buildCard(a ociclient.Announcement) messageCard {
	color := themeColor(a.Type)

	facts := []fact{
		{Name: "Tenancy", Value: s.tenancyLbl},
		{Name: "Tipo", Value: a.Type},
	}
	if a.ReferenceTicketNumber != "" {
		facts = append(facts, fact{Name: "Ticket", Value: a.ReferenceTicketNumber})
	}
	if !a.TimeOneValue.IsZero() {
		label := a.TimeOneTitle
		if label == "" {
			label = "Início"
		}
		facts = append(facts, fact{Name: label, Value: a.TimeOneValue.Format(time.RFC3339)})
	}
	if !a.TimeTwoValue.IsZero() {
		label := a.TimeTwoTitle
		if label == "" {
			label = "Fim"
		}
		facts = append(facts, fact{Name: label, Value: a.TimeTwoValue.Format(time.RFC3339)})
	}
	if len(a.Services) > 0 {
		facts = append(facts, fact{Name: "Serviços", Value: joinCsv(a.Services)})
	}
	if len(a.AffectedRegions) > 0 {
		facts = append(facts, fact{Name: "Regiões", Value: joinCsv(a.AffectedRegions)})
	}

	return messageCard{
		Type:       "MessageCard",
		Context:    "https://schema.org/extensions",
		ThemeColor: color,
		Summary:    fmt.Sprintf("[OCI/%s] %s", s.tenancyLbl, a.Summary),
		Title:      fmt.Sprintf("OCI Announcement — %s", a.Type),
		Sections: []section{
			{
				ActivityTitle:    a.Summary,
				ActivitySubtitle: fmt.Sprintf("Tenancy: **%s**", s.tenancyLbl),
				Facts:            facts,
				Markdown:         true,
			},
		},
	}
}

func themeColor(announcementType string) string {
	switch announcementType {
	case "EMERGENCY_CHANGE", "EMERGENCY_MAINTENANCE", "EMERGENCY_MAINTENANCE_COMPLETE", "EMERGENCY_MAINTENANCE_EXTENDED", "EMERGENCY_MAINTENANCE_RESCHEDULED":
		return "D13438" // red
	case "ACTION_REQUIRED", "ACTION_RECOMMENDED":
		return "F7630C" // orange
	case "PLANNED_CHANGE", "PLANNED_CHANGE_EXTENDED", "PLANNED_CHANGE_RESCHEDULED":
		return "0078D4" // blue
	default:
		return "605E5C" // gray
	}
}

func joinCsv(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

func hostOf(u string) string {
	// tiny helper — don't pull net/url just for logging
	start := 0
	if i := indexOf(u, "://"); i >= 0 {
		start = i + 3
	}
	rest := u[start:]
	if i := indexOf(rest, "/"); i >= 0 {
		return rest[:i]
	}
	return rest
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
