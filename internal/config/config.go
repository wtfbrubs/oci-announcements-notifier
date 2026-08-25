package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

type Config struct {
	LookaheadDays int        `yaml:"lookahead_days"`
	StateDir      string     `yaml:"state_dir"`
	Tenancies     []Tenancy  `yaml:"tenancies"`
}

type Tenancy struct {
	Name              string   `yaml:"name"`
	TenancyOCID       string   `yaml:"tenancy_ocid"`
	UserOCID          string   `yaml:"user_ocid"`
	Fingerprint       string   `yaml:"fingerprint"`
	Region            string   `yaml:"region"`
	PrivateKeyPath    string   `yaml:"private_key_path"`
	TeamsWebhookURL   string   `yaml:"teams_webhook_url"`
	AnnouncementTypes []string `yaml:"announcement_types"`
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
	if err := c.validate(); err != nil {
		return nil, err
	}
	c.applyDefaults()
	return &c, nil
}

func (c *Config) validate() error {
	if len(c.Tenancies) == 0 {
		return fmt.Errorf("config: at least one tenancy required")
	}
	seen := map[string]bool{}
	for i, t := range c.Tenancies {
		if t.Name == "" {
			return fmt.Errorf("tenancy[%d]: name required", i)
		}
		if seen[t.Name] {
			return fmt.Errorf("tenancy[%d]: duplicate name %q", i, t.Name)
		}
		seen[t.Name] = true
		for field, val := range map[string]string{
			"tenancy_ocid":      t.TenancyOCID,
			"user_ocid":         t.UserOCID,
			"fingerprint":       t.Fingerprint,
			"region":            t.Region,
			"private_key_path":  t.PrivateKeyPath,
			"teams_webhook_url": t.TeamsWebhookURL,
		} {
			if val == "" {
				return fmt.Errorf("tenancy %q: %s required", t.Name, field)
			}
		}
	}
	return nil
}

func (c *Config) applyDefaults() {
	if c.LookaheadDays == 0 {
		c.LookaheadDays = 14
	}
	if c.StateDir == "" {
		c.StateDir = "/var/lib/oci-notifier"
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
