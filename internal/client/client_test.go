package client

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sheerwally/confluence/internal/config"
)

func TestClientGet(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Verify Authorization header is exactly "Basic <base64(email:token)>"
		authHeader := r.Header.Get("Authorization")
		expected := "Basic " + base64.StdEncoding.EncodeToString([]byte("user@test.com:test-token"))
		if authHeader != expected {
			t.Errorf("Authorization header = %q, want %q", authHeader, expected)
		}

		// Verify Accept header is application/json
		if accept := r.Header.Get("Accept"); accept != "application/json" {
			t.Errorf("Accept header = %q, want %q", accept, "application/json")
		}

		user, pass, ok := r.BasicAuth()
		if !ok || user != "user@test.com" || pass != "test-token" {
			t.Errorf("bad auth: user=%q pass=%q ok=%v", user, pass, ok)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v2/spaces" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"key": "TEST"})
	}))
	defer server.Close()

	cfg := &config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	}
	c := New(cfg)

	var result map[string]string
	err := c.Get("/api/v2/spaces", &result)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result["key"] != "TEST" {
		t.Errorf("key = %q, want %q", result["key"], "TEST")
	}
}

func TestClientGetHandlesHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"errors":[{"title":"Page not found"}]}`))
	}))
	defer server.Close()

	cfg := &config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	}
	c := New(cfg)

	var result map[string]string
	err := c.Get("/api/v2/pages/999999", &result)
	if err == nil {
		t.Fatal("expected error for 404 response, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "404") {
		t.Errorf("error message missing status code 404: %q", msg)
	}
	if !strings.Contains(msg, "Page not found") {
		t.Errorf("error message missing response body: %q", msg)
	}
	if !strings.Contains(msg, "confluence API error") {
		t.Errorf("error message should mention 'confluence API error': %q", msg)
	}
}

func TestClientGetNilResult(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"some":"payload"}`))
	}))
	defer server.Close()

	cfg := &config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	}
	c := New(cfg)

	// Passing nil result should not error on a 2xx response.
	if err := c.Get("/api/v2/anything", nil); err != nil {
		t.Fatalf("unexpected error with nil result: %v", err)
	}
}

func TestClientGetRespectsTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer server.Close()

	cfg := &config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	}
	c := New(cfg)
	// Sanity check: the default client has a non-zero timeout.
	if c.httpClient.Timeout == 0 {
		t.Fatal("expected New() to set a non-zero HTTP client timeout")
	}
	// Override for a fast behavioral test.
	c.httpClient.Timeout = 100 * time.Millisecond

	start := time.Now()
	err := c.Get("/api/v2/anything", nil)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected timeout error, got nil")
	}
	if elapsed > time.Second {
		t.Errorf("request took %v, expected timeout well under 1s", elapsed)
	}
}

func TestClientGetTrimsTrailingSlashFromBaseURL(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/spaces" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{}`))
	}))
	defer server.Close()

	cfg := &config.Config{
		BaseURL:  server.URL + "/",
		Email:    "user@test.com",
		APIToken: "test-token",
	}
	c := New(cfg)

	if err := c.Get("/api/v2/spaces", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestResolveURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		path    string
		want    string
	}{
		{
			name:    "plain api path appended to wiki base",
			baseURL: "https://example.atlassian.net/wiki",
			path:    "/api/v2/spaces",
			want:    "https://example.atlassian.net/wiki/api/v2/spaces",
		},
		{
			name:    "server-supplied next link with /wiki prefix collapses duplicate",
			baseURL: "https://example.atlassian.net/wiki",
			path:    "/wiki/api/v2/spaces?cursor=abc",
			want:    "https://example.atlassian.net/wiki/api/v2/spaces?cursor=abc",
		},
		{
			name:    "attachment download path with /wiki prefix collapses duplicate",
			baseURL: "https://example.atlassian.net/wiki",
			path:    "/wiki/download/attachments/123/file.png",
			want:    "https://example.atlassian.net/wiki/download/attachments/123/file.png",
		},
		{
			name:    "absolute http URL passes through",
			baseURL: "https://example.atlassian.net/wiki",
			path:    "http://other.example.com/page",
			want:    "http://other.example.com/page",
		},
		{
			name:    "absolute https URL passes through",
			baseURL: "https://example.atlassian.net/wiki",
			path:    "https://cdn.example.com/file.png",
			want:    "https://cdn.example.com/file.png",
		},
		{
			name:    "base without /wiki suffix appends path as-is",
			baseURL: "https://example.atlassian.net",
			path:    "/wiki/api/v2/spaces",
			want:    "https://example.atlassian.net/wiki/api/v2/spaces",
		},
		{
			name:    "trailing slash on base trimmed",
			baseURL: "https://example.atlassian.net/wiki/",
			path:    "/api/v2/spaces",
			want:    "https://example.atlassian.net/wiki/api/v2/spaces",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := New(&config.Config{BaseURL: tc.baseURL, Email: "u@x", APIToken: "t"})
			got := c.resolveURL(tc.path)
			if got != tc.want {
				t.Errorf("resolveURL(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}
