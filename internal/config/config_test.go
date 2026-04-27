package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadFromFile_YAML(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("base_url: https://yaml.atlassian.net/wiki\nemail: yaml@test.com\napi_token: yaml-token\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BaseURL != "https://yaml.atlassian.net/wiki" {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, "https://yaml.atlassian.net/wiki")
	}
	if cfg.Email != "yaml@test.com" {
		t.Errorf("Email = %q, want %q", cfg.Email, "yaml@test.com")
	}
	if cfg.APIToken != "yaml-token" {
		t.Errorf("APIToken = %q, want %q", cfg.APIToken, "yaml-token")
	}
}

func TestLoadFromFile_EnvOverrides(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("base_url: https://yaml.atlassian.net/wiki\nemail: yaml@test.com\napi_token: yaml-token\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CONFLUENCE_BASE_URL", "https://env.atlassian.net/wiki")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "")

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BaseURL != "https://env.atlassian.net/wiki" {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, "https://env.atlassian.net/wiki")
	}
	if cfg.Email != "yaml@test.com" {
		t.Errorf("Email = %q, want %q", cfg.Email, "yaml@test.com")
	}
}

func TestLoadFromFile_EnvOnly(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "https://test.atlassian.net/wiki")
	t.Setenv("CONFLUENCE_EMAIL", "user@test.com")
	t.Setenv("CONFLUENCE_API_TOKEN", "test-token-123")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.BaseURL != "https://test.atlassian.net/wiki" {
		t.Errorf("BaseURL = %q, want %q", cfg.BaseURL, "https://test.atlassian.net/wiki")
	}
	if cfg.Email != "user@test.com" {
		t.Errorf("Email = %q, want %q", cfg.Email, "user@test.com")
	}
	if cfg.APIToken != "test-token-123" {
		t.Errorf("APIToken = %q, want %q", cfg.APIToken, "test-token-123")
	}
}

func TestValidate_MissingBaseURL(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "")
	t.Setenv("CONFLUENCE_EMAIL", "user@test.com")
	t.Setenv("CONFLUENCE_API_TOKEN", "test-token")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	// YAML is empty so base_url must come from env (which is unset).
	if err := os.WriteFile(configPath, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromFile(configPath)
	if err == nil {
		t.Fatal("expected error when base_url is missing, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "CONFLUENCE_BASE_URL") {
		t.Errorf("error message %q should mention CONFLUENCE_BASE_URL", msg)
	}
	if !strings.Contains(msg, "base_url") {
		t.Errorf("error message %q should mention base_url", msg)
	}
}

func TestValidate_MissingEmail(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "https://test.atlassian.net/wiki")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "test-token")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromFile(configPath)
	if err == nil {
		t.Fatal("expected error when email is missing, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "CONFLUENCE_EMAIL") {
		t.Errorf("error message %q should mention CONFLUENCE_EMAIL", msg)
	}
	if !strings.Contains(msg, "email") {
		t.Errorf("error message %q should mention email", msg)
	}
}

func TestObsidianWikilinks_YAMLTrue(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "")
	t.Setenv("CONFLUENCE_OBSIDIAN_WIKILINKS", "")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("base_url: https://yaml.atlassian.net/wiki\nemail: yaml@test.com\napi_token: yaml-token\nobsidian_wikilinks: true\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.ObsidianWikilinks {
		t.Errorf("ObsidianWikilinks = false, want true")
	}
}

func TestObsidianWikilinks_EnvOverridesYAMLFalse(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("base_url: https://yaml.atlassian.net/wiki\nemail: yaml@test.com\napi_token: yaml-token\nobsidian_wikilinks: false\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CONFLUENCE_BASE_URL", "")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "")
	t.Setenv("CONFLUENCE_OBSIDIAN_WIKILINKS", "true")

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.ObsidianWikilinks {
		t.Errorf("ObsidianWikilinks = false with env override, want true")
	}
}

func TestObsidianWikilinks_DefaultFalse(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "")
	t.Setenv("CONFLUENCE_EMAIL", "")
	t.Setenv("CONFLUENCE_API_TOKEN", "")
	t.Setenv("CONFLUENCE_OBSIDIAN_WIKILINKS", "")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	content := []byte("base_url: https://yaml.atlassian.net/wiki\nemail: yaml@test.com\napi_token: yaml-token\n")
	if err := os.WriteFile(configPath, content, 0600); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadFromFile(configPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.ObsidianWikilinks {
		t.Errorf("ObsidianWikilinks = true by default, want false")
	}
}

func TestValidate_MissingToken(t *testing.T) {
	t.Setenv("CONFLUENCE_BASE_URL", "https://test.atlassian.net/wiki")
	t.Setenv("CONFLUENCE_EMAIL", "user@test.com")
	t.Setenv("CONFLUENCE_API_TOKEN", "")

	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte("{}\n"), 0600); err != nil {
		t.Fatal(err)
	}

	_, err := LoadFromFile(configPath)
	if err == nil {
		t.Fatal("expected error when api_token is missing, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "CONFLUENCE_API_TOKEN") {
		t.Errorf("error message %q should mention CONFLUENCE_API_TOKEN", msg)
	}
	if !strings.Contains(msg, "api_token") {
		t.Errorf("error message %q should mention api_token", msg)
	}
}
