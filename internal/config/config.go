package config

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config is the effective runtime config: globals merged with N tenancies.
// Loaded via LoadWithTenancies(globalsPath, tenanciesDir).
type Config struct {
	// LookaheadDays: janela pra frente onde procuramos anúncios pelo TimeOneValue
	// (início da manutenção). Anúncios cuja manutenção não está nesse intervalo
	// são ignorados.
	LookaheadDays int `yaml:"lookahead_days"`

	// Lookback: quanto tempo atrás olhamos pelo TimeCreated do anúncio. Substitui
	// state persistente: cada execução do CronJob só vê anúncios "novos" nessa
	// janela. Deve ser: intervalo do CronJob + margem (ex: 30m + 5m = 35m).
	Lookback time.Duration `yaml:"lookback"`

	// Populated at load time by scanning tenanciesDir.
	Tenancies []Tenancy `yaml:"-"`
}

type Tenancy struct {
	Name              string   `yaml:"name"`
	TenancyOCID       string   `yaml:"tenancy_ocid"`
	UserOCID          string   `yaml:"user_ocid"`
	Fingerprint       string   `yaml:"fingerprint"`
	Region            string   `yaml:"region"`
	PrivateKeyPath    string   `yaml:"private_key_path"`
	AnnouncementTypes []string `yaml:"announcement_types"`
	Notifier          Notifier `yaml:"notifier"`
}

// Notifier configures the destination Sink.
// WebhookURL vs WebhookURLFile: exactly one must be set.
// WebhookURLFile is preferred in production (secret mounted as file).
type Notifier struct {
	Type           string `yaml:"type"`
	WebhookURL     string `yaml:"webhook_url,omitempty"`
	WebhookURLFile string `yaml:"webhook_url_file,omitempty"`
	Username       string `yaml:"username,omitempty"`
}

// LoadWithTenancies reads:
//   - globalsPath: YAML with lookahead_days and lookback (no tenancies).
//   - tenanciesDir: directory scanned for *.yaml, each is one Tenancy.
//
// After parsing, WebhookURLFile is resolved (file read → WebhookURL populated).
func LoadWithTenancies(globalsPath, tenanciesDir string) (*Config, error) {
	c, err := loadGlobals(globalsPath)
	if err != nil {
		return nil, err
	}
	tenancies, err := loadTenanciesDir(tenanciesDir)
	if err != nil {
		return nil, err
	}
	c.Tenancies = tenancies
	c.applyDefaults()
	if err := c.resolveWebhookFiles(); err != nil {
		return nil, err
	}
	if err := c.validate(); err != nil {
		return nil, err
	}
	return c, nil
}

func loadGlobals(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read globals %q: %w", path, err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse globals %q: %w", path, err)
	}
	return &c, nil
}

func loadTenanciesDir(dir string) ([]Tenancy, error) {
	pattern := filepath.Join(dir, "*.yaml")
	files, err := filepath.Glob(pattern)
	if err != nil {
		return nil, fmt.Errorf("glob %q: %w", pattern, err)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no tenancy files found in %q (looking for *.yaml)", dir)
	}
	sort.Strings(files)
	out := make([]Tenancy, 0, len(files))
	for _, f := range files {
		t, err := loadTenancyFile(f)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func loadTenancyFile(path string) (Tenancy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Tenancy{}, fmt.Errorf("read tenancy %q: %w", path, err)
	}
	var t Tenancy
	if err := yaml.Unmarshal(data, &t); err != nil {
		return Tenancy{}, fmt.Errorf("parse tenancy %q: %w", path, err)
	}
	return t, nil
}

func (c *Config) resolveWebhookFiles() error {
	for i := range c.Tenancies {
		n := &c.Tenancies[i].Notifier
		if n.WebhookURLFile == "" {
			continue
		}
		data, err := os.ReadFile(n.WebhookURLFile)
		if err != nil {
			return fmt.Errorf("tenancy %q: read webhook_url_file %q: %w", c.Tenancies[i].Name, n.WebhookURLFile, err)
		}
		n.WebhookURL = strings.TrimSpace(string(data))
	}
	return nil
}

func (c *Config) validate() error {
	if len(c.Tenancies) == 0 {
		return fmt.Errorf("config: at least one tenancy required")
	}
	seen := map[string]bool{}
	validTypes := map[string]bool{"discord": true, "teams": true}

	for i, t := range c.Tenancies {
		if t.Name == "" {
			return fmt.Errorf("tenancy[%d]: name required", i)
		}
		if seen[t.Name] {
			return fmt.Errorf("tenancy[%d]: duplicate name %q", i, t.Name)
		}
		seen[t.Name] = true

		for field, val := range map[string]string{
			"tenancy_ocid":     t.TenancyOCID,
			"user_ocid":        t.UserOCID,
			"fingerprint":      t.Fingerprint,
			"region":           t.Region,
			"private_key_path": t.PrivateKeyPath,
		} {
			if val == "" {
				return fmt.Errorf("tenancy %q: %s required", t.Name, field)
			}
		}
		if t.Notifier.Type == "" {
			return fmt.Errorf("tenancy %q: notifier.type required (discord|teams)", t.Name)
		}
		if !validTypes[t.Notifier.Type] {
			return fmt.Errorf("tenancy %q: notifier.type %q not supported (want: discord|teams)", t.Name, t.Notifier.Type)
		}
		if t.Notifier.WebhookURL == "" {
			return fmt.Errorf("tenancy %q: notifier.webhook_url or notifier.webhook_url_file required", t.Name)
		}
	}
	return nil
}

func (c *Config) applyDefaults() {
	if c.LookaheadDays == 0 {
		c.LookaheadDays = 14
	}
	if c.Lookback == 0 {
		c.Lookback = 35 * time.Minute
	}
	defaultTypes := []string{
		"ACTION_REQUIRED",
		"EMERGENCY_CHANGE",
		"EMERGENCY_MAINTENANCE",
		"PLANNED_CHANGE",
	}
	for i := range c.Tenancies {
		if len(c.Tenancies[i].AnnouncementTypes) == 0 {
			c.Tenancies[i].AnnouncementTypes = defaultTypes
		}
	}
}
