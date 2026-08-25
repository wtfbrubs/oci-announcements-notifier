package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

type Config struct {
	// LookaheadDays: janela pra frente onde procuramos anúncios pelo TimeOneValue
	// (início da manutenção). Anúncios cuja manutenção não está nesse intervalo
	// são ignorados.
	LookaheadDays int `yaml:"lookahead_days"`

	// Lookback: quanto tempo atrás olhamos pelo TimeCreated. Anúncios criados
	// antes de now-Lookback são ignorados. Isso é o que substitui o state:
	// a cada execução do CronJob, só vemos anúncios "novos".
	//
	// Deve ser: intervalo do CronJob + pequena margem de overlap (ex: 5min)
	// pra tolerar atrasos de execução.
	Lookback time.Duration `yaml:"lookback"`

	Tenancies []Tenancy `yaml:"tenancies"`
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

// Notifier holds the config for the pluggable delivery Sink.
// Adding a new backend? Extend factory.go in internal/notify.
type Notifier struct {
	Type       string `yaml:"type"`               // "discord" | "teams"
	WebhookURL string `yaml:"webhook_url"`
	Username   string `yaml:"username,omitempty"` // discord-only, optional
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var c Config
	if err := yaml.Unmarshal(data, &c); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	c.applyDefaults()
	if err := c.validate(); err != nil {
		return nil, err
	}
	return &c, nil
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
			return fmt.Errorf("tenancy %q: notifier.webhook_url required", t.Name)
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
