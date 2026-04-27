package client

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestResolvePageIDOfflineForms covers every input form that does not require
// a network call for the resolution itself (numeric ID + every URL variant).
// Title-based lookups (SPACEKEY:Title, display URL) are covered in their own
// tests because they hit the API.
func TestResolvePageIDOfflineForms(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantID  string
	}{
		{
			name:   "numeric id",
			input:  "123456",
			wantID: "123456",
		},
		{
			name:   "long numeric id",
			input:  "9876543210",
			wantID: "9876543210",
		},
		{
			name:   "modern URL with title slug",
			input:  "https://example.atlassian.net/wiki/spaces/ENG/pages/123456/My+Page+Title",
			wantID: "123456",
		},
		{
			name:   "modern URL without title slug",
			input:  "https://example.atlassian.net/wiki/spaces/ENG/pages/123456",
			wantID: "123456",
		},
		{
			name:   "modern URL with trailing slash",
			input:  "https://example.atlassian.net/wiki/spaces/ENG/pages/123456/",
			wantID: "123456",
		},
		{
			name:   "short URL (spaces/KEY/pages/ID)",
			input:  "https://example.atlassian.net/wiki/spaces/OPS/pages/789",
			wantID: "789",
		},
		{
			name:   "classic URL with pageId query",
			input:  "https://example.atlassian.net/wiki/pages/viewpage.action?pageId=42",
			wantID: "42",
		},
		{
			name:   "classic URL with extra query params",
			input:  "https://example.atlassian.net/wiki/pages/viewpage.action?pageId=42&foo=bar",
			wantID: "42",
		},
	}

	// These cases should NOT make any network call — use a server that fails the test if hit.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network call for offline form: %s", r.URL.String())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(server.URL)
			got, err := c.ResolvePageID(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.wantID {
				t.Errorf("ResolvePageID(%q) = %q, want %q", tc.input, got, tc.wantID)
			}
		})
	}
}

// TestResolvePageIDSpaceKeyTitleShorthand checks that `SPACEKEY:Page Title`
// resolves via a v2 /pages?space-id=X&title=Y lookup.
func TestResolvePageIDSpaceKeyTitleShorthand(t *testing.T) {
	var capturedSpaceID, capturedTitle string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/spaces":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "DEV", "name": "Developer Docs", "type": "global"},
				},
				"_links": map[string]string{},
			})
		case "/api/v2/pages":
			capturedSpaceID = r.URL.Query().Get("space-id")
			capturedTitle = r.URL.Query().Get("title")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{
					pageJSON("777", "My Page Title", "100", "2026-04-01T00:00:00Z"),
				},
				"_links": map[string]string{},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	id, err := c.ResolvePageID("DEV:My Page Title")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "777" {
		t.Errorf("ResolvePageID = %q, want 777", id)
	}
	if capturedSpaceID != "100" {
		t.Errorf("expected space-id=100, got %q", capturedSpaceID)
	}
	if capturedTitle != "My Page Title" {
		t.Errorf("expected title=My Page Title (decoded), got %q", capturedTitle)
	}
}

// TestResolvePageIDSpaceKeyTitleUnknownSpace checks the error path for an
// unknown space key in the SPACEKEY:Title shorthand.
func TestResolvePageIDSpaceKeyTitleUnknownSpace(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/spaces" {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "DEV", "name": "Developer Docs", "type": "global"},
				},
				"_links": map[string]string{},
			})
			return
		}
		t.Errorf("should not reach %s when space key unknown", r.URL.Path)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.ResolvePageID("NOPE:Some Page")
	if err == nil {
		t.Fatal("expected error for unknown space key, got nil")
	}
	if !strings.Contains(err.Error(), "NOPE") {
		t.Errorf("error should name the unknown key, got %v", err)
	}
}

// TestResolvePageIDSpaceKeyTitleNotFound checks that a space+title lookup
// that returns zero results errors out naming the title.
func TestResolvePageIDSpaceKeyTitleNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/spaces":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "DEV", "name": "Developer Docs", "type": "global"},
				},
				"_links": map[string]string{},
			})
		case "/api/v2/pages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{},
				"_links":  map[string]string{},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.ResolvePageID("DEV:Ghost Page")
	if err == nil {
		t.Fatal("expected error when no page matches title, got nil")
	}
	if !strings.Contains(err.Error(), "Ghost Page") {
		t.Errorf("error should name the missing title, got %v", err)
	}
}

// TestResolvePageIDDisplayURL covers the `.../wiki/display/<KEY>/<Title>`
// form. The title in the path is URL-encoded; the resolver must decode it
// before hitting the v2 pages API.
func TestResolvePageIDDisplayURL(t *testing.T) {
	cases := []struct {
		name       string
		input      string
		wantSpace  string
		wantTitle  string
		wantID     string
	}{
		{
			name:      "plus-encoded spaces",
			input:     "https://example.atlassian.net/wiki/display/DEV/My+Page",
			wantSpace: "DEV",
			wantTitle: "My Page",
			wantID:    "111",
		},
		{
			name:      "percent-encoded ampersand",
			input:     "https://example.atlassian.net/wiki/display/DEV/R%26D",
			wantSpace: "DEV",
			wantTitle: "R&D",
			wantID:    "222",
		},
		{
			name:      "percent-encoded space (20)",
			input:     "https://example.atlassian.net/wiki/display/DEV/Hello%20World",
			wantSpace: "DEV",
			wantTitle: "Hello World",
			wantID:    "333",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var capturedTitle, capturedSpaceID string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v2/spaces":
					_ = json.NewEncoder(w).Encode(map[string]any{
						"results": []map[string]string{
							{"id": "100", "key": "DEV", "name": "Developer Docs", "type": "global"},
						},
						"_links": map[string]string{},
					})
				case "/api/v2/pages":
					capturedSpaceID = r.URL.Query().Get("space-id")
					capturedTitle = r.URL.Query().Get("title")
					_ = json.NewEncoder(w).Encode(map[string]any{
						"results": []map[string]any{
							pageJSON(tc.wantID, tc.wantTitle, "100", "2026-04-01T00:00:00Z"),
						},
						"_links": map[string]string{},
					})
				default:
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
			}))
			defer server.Close()

			c := newTestClient(server.URL)
			id, err := c.ResolvePageID(tc.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if id != tc.wantID {
				t.Errorf("ResolvePageID(%q) = %q, want %q", tc.input, id, tc.wantID)
			}
			if capturedSpaceID != "100" {
				t.Errorf("expected space-id=100, got %q", capturedSpaceID)
			}
			if capturedTitle != tc.wantTitle {
				t.Errorf("expected decoded title=%q, got %q", tc.wantTitle, capturedTitle)
			}
		})
	}
}

// TestResolvePageIDUnknownFormatError asserts the error message lists the
// expected forms so users can self-correct.
func TestResolvePageIDUnknownFormatError(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{"empty string", ""},
		{"whitespace only", "   "},
		{"nonsense word", "gibberish"},
		{"not a URL and not SPACE:Title", "just-a-slug-no-colon"},
		{"URL without recognized path", "https://example.atlassian.net/wiki/unknown/path"},
	}

	// Resolver should not hit the network on pure format errors.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected network call for unknown format: %s", r.URL.String())
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(server.URL)
			_, err := c.ResolvePageID(tc.input)
			if err == nil {
				t.Fatalf("expected error for %q, got nil", tc.input)
			}
			msg := err.Error()
			// Error should list the expected forms so users can self-correct.
			wantTerms := []string{"numeric", "URL", "SPACE"}
			for _, term := range wantTerms {
				if !strings.Contains(msg, term) {
					t.Errorf("error message %q missing expected term %q", msg, term)
				}
			}
		})
	}
}

// TestResolvePageIDTinyURLSingleHop verifies that a tiny URL
// (/wiki/x/<token>) is followed via redirect to a modern URL and the
// page ID is extracted from the Location target. Uses an ABSOLUTE
// Location in the redirect response.
func TestResolvePageIDTinyURLSingleHop(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/x/abc123":
			// Tiny URL redirects to a modern URL.
			w.Header().Set("Location", server.URL+"/wiki/spaces/ENG/pages/555123/My+Page")
			w.WriteHeader(http.StatusMovedPermanently)
		default:
			t.Errorf("unexpected request path: %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	id, err := c.ResolvePageID(server.URL + "/wiki/x/abc123")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "555123" {
		t.Errorf("ResolvePageID tiny URL = %q, want 555123", id)
	}
}

// TestResolvePageIDTinyURLChainedRedirects verifies that a chain of
// tiny → tiny → modern redirects resolves correctly. The intermediate
// Location uses a RELATIVE path to exercise relative-URL resolution
// against the base URL.
func TestResolvePageIDTinyURLChainedRedirects(t *testing.T) {
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/wiki/x/first":
			// Redirect to another tiny URL using a RELATIVE location.
			w.Header().Set("Location", "/wiki/x/second")
			w.WriteHeader(http.StatusMovedPermanently)
		case "/wiki/x/second":
			// Redirect to a modern URL (absolute).
			w.Header().Set("Location", server.URL+"/wiki/spaces/OPS/pages/987654")
			w.WriteHeader(http.StatusMovedPermanently)
		default:
			t.Errorf("unexpected request path: %s", r.URL.Path)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	id, err := c.ResolvePageID(server.URL + "/wiki/x/first")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "987654" {
		t.Errorf("ResolvePageID chained tiny URLs = %q, want 987654", id)
	}
}

// TestResolvePageIDTinyURLLoopCap asserts that a redirect loop
// (tiny → same tiny → ...) is detected within 5 hops and returns a
// clear error.
func TestResolvePageIDTinyURLLoopCap(t *testing.T) {
	hitCount := 0
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wiki/x/loop" {
			hitCount++
			// Always redirect back to itself.
			w.Header().Set("Location", server.URL+"/wiki/x/loop")
			w.WriteHeader(http.StatusMovedPermanently)
			return
		}
		t.Errorf("unexpected request path: %s", r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.ResolvePageID(server.URL + "/wiki/x/loop")
	if err == nil {
		t.Fatal("expected redirect-loop error, got nil")
	}
	msg := err.Error()
	// Error message should clearly flag the loop / hop cap.
	if !strings.Contains(msg, "loop") && !strings.Contains(msg, "too many") && !strings.Contains(msg, "hops") {
		t.Errorf("expected loop/hop cap error, got: %v", err)
	}
	// We must have stopped — not ran forever. The cap is 5 hops, so the
	// server should be hit at most ~5 times (not hundreds).
	if hitCount > 10 {
		t.Errorf("loop cap not enforced: server hit %d times", hitCount)
	}
	if hitCount == 0 {
		t.Error("tiny URL handler was never invoked; redirect follow not attempted")
	}
}
