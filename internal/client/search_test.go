package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

// v1SearchResultJSON builds a minimal v1 /rest/api/content/search result item.
func v1SearchResultJSON(id, title, spaceKey, spaceID, spaceName, when, authorID string) map[string]any {
	return map[string]any{
		"id":    id,
		"type":  "page",
		"title": title,
		"space": map[string]any{
			"key":  spaceKey,
			"id":   spaceID,
			"name": spaceName,
		},
		"version": map[string]any{
			"number": 3,
			"when":   when,
			"by":     map[string]any{"accountId": authorID},
		},
		"body": map[string]any{
			"storage": map[string]any{
				"value":          "<p>body " + id + "</p>",
				"representation": "storage",
			},
		},
		"_links": map[string]any{
			"webui": "/spaces/" + spaceKey + "/pages/" + id + "/",
		},
	}
}

func TestSearchSendsCQLURLEncoded(t *testing.T) {
	var capturedRawCQL string
	var capturedExpand string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/rest/api/content/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		// Capture the raw (undecoded) cql param to verify encoding.
		capturedRawCQL = rawQueryParam(r.URL.RawQuery, "cql")
		capturedExpand = r.URL.Query().Get("expand")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results":   []map[string]any{},
			"start":     0,
			"limit":     25,
			"size":      0,
			"totalSize": 0,
			"_links":    map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	cql := `space = "DEV" AND label = foo`
	if _, err := c.Search(cql, 0); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The v1 API expects a URL-encoded cql value. url.Values.Encode uses
	// '+' for spaces, which is what net/url produces.
	wantEncoded := url.QueryEscape(cql)
	// QueryEscape uses %20 for spaces; Encode() uses '+'. Either is valid
	// URL encoding — accept both.
	wantEncodedPlus := strings.ReplaceAll(wantEncoded, "%20", "+")
	if capturedRawCQL != wantEncoded && capturedRawCQL != wantEncodedPlus {
		t.Errorf("cql not URL-encoded correctly\n got: %q\nwant: %q or %q", capturedRawCQL, wantEncoded, wantEncodedPlus)
	}

	// Also verify the decoded value round-trips — the server should see
	// exactly the input string.
	decoded, err := url.QueryUnescape(capturedRawCQL)
	if err != nil {
		t.Fatalf("cql not valid URL encoding: %v", err)
	}
	if decoded != cql {
		t.Errorf("decoded cql = %q, want %q", decoded, cql)
	}

	if !strings.Contains(capturedExpand, "body.storage") ||
		!strings.Contains(capturedExpand, "version") ||
		!strings.Contains(capturedExpand, "space") {
		t.Errorf("expand should include body.storage, version, space; got %q", capturedExpand)
	}
}

// rawQueryParam extracts the raw (still-encoded) value for `key` from a raw
// query string, without going through url.ParseQuery (which decodes).
func rawQueryParam(rawQuery, key string) string {
	for _, part := range strings.Split(rawQuery, "&") {
		if idx := strings.IndexByte(part, '='); idx >= 0 {
			if part[:idx] == key {
				return part[idx+1:]
			}
		}
	}
	return ""
}

func TestSearchPaginatesViaStart(t *testing.T) {
	var calls int
	var capturedStarts []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path != "/rest/api/content/search" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		calls++
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		capturedStarts = append(capturedStarts, r.URL.Query().Get("start"))

		totalSize := 50
		// Build 25 results per call.
		results := make([]map[string]any, 0, 25)
		for i := 0; i < 25; i++ {
			id := fmt.Sprintf("%d", start+i+1)
			results = append(results, v1SearchResultJSON(id, "P "+id, "DEV", "100", "Dev", "2026-04-01T00:00:00Z", "acc-"+id))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results":   results,
			"start":     start,
			"limit":     25,
			"size":      25,
			"totalSize": totalSize,
			"_links":    map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.Search(`label = foo`, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Errorf("expected 2 paginated calls, got %d (starts=%v)", calls, capturedStarts)
	}
	if len(pages) != 50 {
		t.Errorf("expected 50 results across pagination, got %d", len(pages))
	}
	if len(capturedStarts) >= 2 {
		if capturedStarts[0] != "0" {
			t.Errorf("first call start = %q, want 0", capturedStarts[0])
		}
		if capturedStarts[1] != "25" {
			t.Errorf("second call start = %q, want 25", capturedStarts[1])
		}
	}
}

func TestSearchLimitZeroReturnsAll(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		calls++
		start, _ := strconv.Atoi(r.URL.Query().Get("start"))
		total := 30
		remaining := total - start
		if remaining > 25 {
			remaining = 25
		}
		results := make([]map[string]any, 0, remaining)
		for i := 0; i < remaining; i++ {
			id := fmt.Sprintf("%d", start+i+1)
			results = append(results, v1SearchResultJSON(id, "P "+id, "DEV", "100", "Dev", "2026-04-01T00:00:00Z", "a"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results":   results,
			"start":     start,
			"limit":     25,
			"size":      remaining,
			"totalSize": total,
			"_links":    map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.Search(`type = page`, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 30 {
		t.Errorf("Limit=0 expected 30 results, got %d", len(pages))
	}
	if calls != 2 {
		t.Errorf("expected 2 calls to reach totalSize=30, got %d", calls)
	}
}

func TestSearchLimitCapsResults(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		calls++
		// Return 25 results with totalSize=100 — but with Limit=5 we should
		// only make one call and cap the result.
		results := make([]map[string]any, 0, 25)
		for i := 0; i < 25; i++ {
			id := fmt.Sprintf("%d", i+1)
			results = append(results, v1SearchResultJSON(id, "P "+id, "DEV", "100", "Dev", "2026-04-01T00:00:00Z", "a"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results":   results,
			"start":     0,
			"limit":     25,
			"size":      25,
			"totalSize": 100,
			"_links":    map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.Search(`type = page`, 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 5 {
		t.Errorf("expected Limit=5 to yield 5 results, got %d", len(pages))
	}
	if calls != 1 {
		t.Errorf("expected only 1 API call for Limit=5, got %d", calls)
	}
}

func TestSearchMapsV1ResponseToPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{
				v1SearchResultJSON("12345", "Page Title", "DEV", "100", "Development", "2026-04-01T12:00:00Z", "abc"),
			},
			"start":     0,
			"limit":     25,
			"size":      1,
			"totalSize": 1,
			"_links":    map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.Search(`space = DEV`, 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 page, got %d", len(pages))
	}
	p := pages[0]
	if p.ID != "12345" {
		t.Errorf("ID = %q, want 12345", p.ID)
	}
	if p.Title != "Page Title" {
		t.Errorf("Title = %q, want Page Title", p.Title)
	}
	if p.SpaceKey != "DEV" {
		t.Errorf("SpaceKey = %q, want DEV (from v1 space.key)", p.SpaceKey)
	}
	if p.SpaceID != "100" {
		t.Errorf("SpaceID = %q, want 100 (from v1 space.id)", p.SpaceID)
	}
	if p.Body.Storage.Value != "<p>body 12345</p>" {
		t.Errorf("Body.Storage.Value = %q, want <p>body 12345</p>", p.Body.Storage.Value)
	}
	if p.Version.Number != 3 {
		t.Errorf("Version.Number = %d, want 3", p.Version.Number)
	}
	wantTime, _ := time.Parse(time.RFC3339, "2026-04-01T12:00:00Z")
	if !p.Version.CreatedAt.Equal(wantTime) {
		t.Errorf("Version.CreatedAt = %v, want %v (mapped from v1 version.when)", p.Version.CreatedAt, wantTime)
	}
	if p.Version.AuthorID != "abc" {
		t.Errorf("Version.AuthorID = %q, want abc (from v1 version.by.accountId)", p.Version.AuthorID)
	}
	if p.Links.WebUI != "/spaces/DEV/pages/12345/" {
		t.Errorf("Links.WebUI = %q, want /spaces/DEV/pages/12345/", p.Links.WebUI)
	}
}

func TestSearchNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"message":"bad cql"}`)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.Search(`invalid cql here`, 0)
	if err == nil {
		t.Fatal("expected error on 400 response, got nil")
	}
	if !strings.Contains(err.Error(), "400") {
		t.Errorf("error should mention 400, got %v", err)
	}
}
