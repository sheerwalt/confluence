package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

type Config struct {
	BaseURL  string `yaml:"base_url"`
	Email    string `yaml:"email"`
	APIToken string `yaml:"api_token"`

	// ObsidianWikilinks, when true, makes storage-format conversion emit
	// Obsidian wikilinks for cross-page references ([[Title]]) and
	// embedded attachments (![[file.png]]) instead of the standard
	// markdown forms. Default is false — standard markdown output. Can
	// also be set via the CONFLUENCE_OBSIDIAN_WIKILINKS env var.
	ObsidianWikilinks bool `yaml:"obsidian_wikilinks"`
}

func Load() (*Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return fromEnvOnly()
	}
	configPath := filepath.Join(home, ".confluence", "config.yaml")
	if _, err := os.Stat(configPath); err != nil {
		return fromEnvOnly()
	}
	return LoadFromFile(configPath)
}

func LoadFromFile(path string) (*Config, error) {
	cfg := &Config{}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}
	applyEnvOverrides(cfg)
	return cfg, cfg.validate()
}

func fromEnvOnly() (*Config, error) {
	cfg := &Config{}
	applyEnvOverrides(cfg)
	return cfg, cfg.validate()
}

func applyEnvOverrides(cfg *Config) {
	if v := os.Getenv("CONFLUENCE_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv("CONFLUENCE_EMAIL"); v != "" {
		cfg.Email = v
	}
	if v := os.Getenv("CONFLUENCE_API_TOKEN"); v != "" {
		cfg.APIToken = v
	}
	if v := os.Getenv("CONFLUENCE_OBSIDIAN_WIKILINKS"); v != "" {
		cfg.ObsidianWikilinks = isEnvTrue(v)
	}
}

// isEnvTrue returns true for "1", "true", "yes" (case-insensitive). Any
// other non-empty value explicitly disables the flag so a user who sets
// CONFLUENCE_OBSIDIAN_WIKILINKS=false in their shell overrides a yaml
// "obsidian_wikilinks: true" — the env var always wins.
func isEnvTrue(v string) bool {
	switch strings.ToLower(v) {
	case "1", "true", "yes":
		return true
	}
	return false
}

func (c *Config) validate() error {
	if c.BaseURL == "" {
		return fmt.Errorf("base_url is required (set CONFLUENCE_BASE_URL or configure ~/.confluence/config.yaml)")
	}
	if c.Email == "" {
		return fmt.Errorf("email is required (set CONFLUENCE_EMAIL or configure ~/.confluence/config.yaml)")
	}
	if c.APIToken == "" {
		return fmt.Errorf("api_token is required (set CONFLUENCE_API_TOKEN or configure ~/.confluence/config.yaml)")
	}
	return nil
}
