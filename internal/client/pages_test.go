package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sheerwally/confluence/internal/config"
)

// newTestClient constructs a client pointing at a test server.
func newTestClient(baseURL string) *Client {
	return New(&config.Config{
		BaseURL:  baseURL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})
}

// serveEmptySpacesIfAsked intercepts /api/v2/spaces requests with an
// empty list response. ListPages now populates SpaceKey via the shared
// spaces cache, so every test handler needs to respond to this path.
// Returns true if the request was handled.
func serveEmptySpacesIfAsked(w http.ResponseWriter, r *http.Request) bool {
	if !strings.HasPrefix(r.URL.Path, "/api/v2/spaces") {
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"results":[],"_links":{}}`))
	return true
}

// pageJSON is a small helper for building minimal Page JSON in tests.
func pageJSON(id, title, spaceID, updated string) map[string]any {
	return map[string]any{
		"id":      id,
		"title":   title,
		"spaceId": spaceID,
		"version": map[string]any{
			"number":    1,
			"createdAt": updated,
			"authorId":  "acc-" + id,
		},
		"_links": map[string]any{"webui": "/wiki/spaces/X/pages/" + id},
	}
}

func TestListPagesSpaceKeysResolvedAndPassedAsParams(t *testing.T) {
	var spacesCalls, pagesCalls int
	var capturedSpaceIDs []string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/spaces":
			spacesCalls++
			resp := map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
					{"id": "200", "key": "OPS", "name": "Operations", "type": "global"},
					{"id": "300", "key": "HR", "name": "HR", "type": "global"},
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "/api/v2/pages":
			pagesCalls++
			capturedSpaceIDs = r.URL.Query()["space-id"]
			resp := map[string]any{
				"results": []map[string]any{
					pageJSON("1", "One", "100", "2026-04-01T00:00:00Z"),
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)

	pages, err := c.ListPages(PageListOpts{SpaceKeys: []string{"ENG", "HR"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spacesCalls != 1 {
		t.Errorf("expected exactly 1 /spaces call, got %d", spacesCalls)
	}
	if pagesCalls < 1 {
		t.Errorf("expected at least 1 /pages call, got %d", pagesCalls)
	}

	// Verify the correct space IDs were sent as repeated space-id params.
	wantIDs := map[string]bool{"100": false, "300": false}
	for _, id := range capturedSpaceIDs {
		if _, ok := wantIDs[id]; ok {
			wantIDs[id] = true
		} else {
			t.Errorf("unexpected space-id param %q", id)
		}
	}
	for id, seen := range wantIDs {
		if !seen {
			t.Errorf("expected space-id=%q to be sent", id)
		}
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 page, got %d", len(pages))
	}
}

func TestListPagesUnknownSpaceKeyReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/spaces":
			resp := map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Errorf("should not reach %s when unknown key present", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.ListPages(PageListOpts{SpaceKeys: []string{"NOPE"}})
	if err == nil {
		t.Fatal("expected error for unknown space key, got nil")
	}
	if !strings.Contains(err.Error(), "NOPE") {
		t.Errorf("error should name the unknown key, got %v", err)
	}
}

func TestListPagesFollowsPaginationCursor(t *testing.T) {
	var callCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveEmptySpacesIfAsked(w, r) {
			return
		}
		if r.URL.Path != "/api/v2/pages" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		callCount++
		w.Header().Set("Content-Type", "application/json")

		cursor := r.URL.Query().Get("cursor")
		switch cursor {
		case "":
			resp := map[string]any{
				"results": []map[string]any{
					pageJSON("1", "One", "100", "2026-04-01T00:00:00Z"),
					pageJSON("2", "Two", "100", "2026-04-02T00:00:00Z"),
				},
				"_links": map[string]string{"next": "/api/v2/pages?cursor=xyz"},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "xyz":
			resp := map[string]any{
				"results": []map[string]any{
					pageJSON("3", "Three", "100", "2026-04-03T00:00:00Z"),
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Errorf("unexpected cursor: %s", cursor)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 2 {
		t.Errorf("expected 2 pagination calls, got %d", callCount)
	}
	if len(pages) != 3 {
		t.Fatalf("expected 3 pages across pagination, got %d", len(pages))
	}
	if pages[0].ID != "1" || pages[1].ID != "2" || pages[2].ID != "3" {
		t.Errorf("unexpected page order: %v", pages)
	}
}

func TestListPagesLabelFilterIntersects(t *testing.T) {
	// Three pages returned by /pages; each has a different label set.
	// Request requires {"alpha", "beta"}. Only page "2" has both.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveEmptySpacesIfAsked(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/pages":
			resp := map[string]any{
				"results": []map[string]any{
					pageJSON("1", "One", "100", "2026-04-01T00:00:00Z"),
					pageJSON("2", "Two", "100", "2026-04-02T00:00:00Z"),
					pageJSON("3", "Three", "100", "2026-04-03T00:00:00Z"),
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case r.URL.Path == "/api/v2/pages/1/labels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{"name": "alpha"}},
				"_links":  map[string]string{},
			})
		case r.URL.Path == "/api/v2/pages/2/labels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{"name": "alpha"}, {"name": "beta"}, {"name": "gamma"}},
				"_links":  map[string]string{},
			})
		case r.URL.Path == "/api/v2/pages/3/labels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{"name": "beta"}},
				"_links":  map[string]string{},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{Labels: []string{"alpha", "beta"}})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 page matching both labels, got %d: %+v", len(pages), pages)
	}
	if pages[0].ID != "2" {
		t.Errorf("expected page 2, got %s", pages[0].ID)
	}
	// Labels should be populated on the returned page.
	if len(pages[0].Labels) != 3 {
		t.Errorf("expected labels populated (3), got %v", pages[0].Labels)
	}
}

func TestListPagesUpdatedSinceFilters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveEmptySpacesIfAsked(w, r) {
			return
		}
		if r.URL.Path != "/api/v2/pages" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"results": []map[string]any{
				pageJSON("old", "Old", "100", "2026-01-01T00:00:00Z"),
				pageJSON("mid", "Mid", "100", "2026-03-01T00:00:00Z"),
				pageJSON("new", "New", "100", "2026-04-15T00:00:00Z"),
			},
			"_links": map[string]string{},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	cutoff, _ := time.Parse(time.RFC3339, "2026-03-15T00:00:00Z")
	pages, err := c.ListPages(PageListOpts{UpdatedSince: cutoff})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("expected 1 page newer than cutoff, got %d: %+v", len(pages), pages)
	}
	if pages[0].ID != "new" {
		t.Errorf("expected id=new, got %s", pages[0].ID)
	}
}

func TestListPagesTitleContainsCaseInsensitive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"results": []map[string]any{
				pageJSON("1", "Project Roadmap", "100", "2026-04-01T00:00:00Z"),
				pageJSON("2", "Team OKRs", "100", "2026-04-02T00:00:00Z"),
				pageJSON("3", "roadmap details", "100", "2026-04-03T00:00:00Z"),
				pageJSON("4", "Budget", "100", "2026-04-04T00:00:00Z"),
			},
			"_links": map[string]string{},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{TitleContains: "ROADMAP"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("expected 2 matching pages (case-insensitive), got %d: %+v", len(pages), pages)
	}
	gotIDs := map[string]bool{pages[0].ID: true, pages[1].ID: true}
	if !gotIDs["1"] || !gotIDs["3"] {
		t.Errorf("expected ids 1 and 3, got %v", gotIDs)
	}
}

func TestListPagesLimitZeroReturnsAll(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"results": []map[string]any{
				pageJSON("1", "One", "100", "2026-04-01T00:00:00Z"),
				pageJSON("2", "Two", "100", "2026-04-02T00:00:00Z"),
				pageJSON("3", "Three", "100", "2026-04-03T00:00:00Z"),
				pageJSON("4", "Four", "100", "2026-04-04T00:00:00Z"),
			},
			"_links": map[string]string{},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{Limit: 0})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 4 {
		t.Fatalf("expected 4 pages with Limit=0, got %d", len(pages))
	}
}

func TestListPagesLimitCapsResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"results": []map[string]any{
				pageJSON("1", "One", "100", "2026-04-01T00:00:00Z"),
				pageJSON("2", "Two", "100", "2026-04-02T00:00:00Z"),
				pageJSON("3", "Three", "100", "2026-04-03T00:00:00Z"),
				pageJSON("4", "Four", "100", "2026-04-04T00:00:00Z"),
			},
			"_links": map[string]string{},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{Limit: 2})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("expected 2 pages with Limit=2, got %d", len(pages))
	}
}

// TestListPagesLimitAppliesAfterLocalFilter verifies that Limit operates on
// the post-filter result set, not the raw API page count. We return 10 pages,
// label-filter keeps 5, and Limit=3 should yield 3.
func TestListPagesLimitAppliesAfterLocalFilter(t *testing.T) {
	var mu sync.Mutex
	labelCalls := map[string]int{}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveEmptySpacesIfAsked(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/v2/pages" {
			results := make([]map[string]any, 0, 10)
			for i := 1; i <= 10; i++ {
				results = append(results, pageJSON(fmt.Sprintf("%d", i), fmt.Sprintf("Page %d", i), "100", "2026-04-01T00:00:00Z"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": results,
				"_links":  map[string]string{},
			})
			return
		}
		// labels endpoint: odd ids get label "keep", evens get "skip" → 5 match.
		var id string
		if n, err := fmt.Sscanf(r.URL.Path, "/api/v2/pages/%s", &id); err != nil || n != 1 {
			t.Errorf("unexpected path: %s", r.URL.Path)
			return
		}
		// Strip trailing "/labels"
		id = strings.TrimSuffix(id, "/labels")
		mu.Lock()
		labelCalls[id]++
		mu.Unlock()
		label := "skip"
		// odd numeric IDs (1,3,5,7,9) → "keep"
		if len(id) > 0 && (id[len(id)-1]-'0')%2 == 1 {
			label = "keep"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]string{{"name": label}},
			"_links":  map[string]string{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{Labels: []string{"keep"}, Limit: 3})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(pages) != 3 {
		t.Fatalf("expected Limit=3 to cap post-filter results, got %d: %+v", len(pages), pages)
	}
	// Sanity: the kept pages should all be odd IDs.
	for _, p := range pages {
		last := p.ID[len(p.ID)-1]
		if (last-'0')%2 != 1 {
			t.Errorf("expected only odd-id pages after label filter, got id=%s", p.ID)
		}
	}
}

func TestListPagesParentIDUsesChildrenEndpoint(t *testing.T) {
	var hitChildren bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if serveEmptySpacesIfAsked(w, r) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/pages/555/children":
			hitChildren = true
			resp := map[string]any{
				"results": []map[string]any{
					pageJSON("a", "Child A", "100", "2026-04-01T00:00:00Z"),
					pageJSON("b", "Child B", "100", "2026-04-02T00:00:00Z"),
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "/api/v2/pages":
			t.Errorf("should not hit /pages when ParentID set")
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	pages, err := c.ListPages(PageListOpts{ParentID: "555"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !hitChildren {
		t.Error("expected children endpoint to be called")
	}
	if len(pages) != 2 {
		t.Fatalf("expected 2 children, got %d", len(pages))
	}
}

func TestListPagesNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"errors":[{"title":"boom"}]}`)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.ListPages(PageListOpts{})
	if err == nil {
		t.Fatal("expected error on 500 response, got nil")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error should mention 500, got %v", err)
	}
}

// --- GetPage tests ---

func TestGetPageSendsBodyFormatStorageAndCorrectPath(t *testing.T) {
	var capturedPath, capturedBodyFormat string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/pages/42":
			capturedPath = r.URL.Path
			capturedBodyFormat = r.URL.Query().Get("body-format")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      "42",
				"title":   "Hello",
				"spaceId": "100",
				"version": map[string]any{"number": 1, "createdAt": "2026-04-01T00:00:00Z", "authorId": "a1"},
				"body": map[string]any{
					"storage": map[string]any{"value": "<p>hi</p>", "representation": "storage"},
				},
				"_links": map[string]any{"webui": "/wiki/spaces/X/pages/42"},
			})
		case "/api/v2/pages/42/labels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{},
				"_links":  map[string]string{},
			})
		case "/api/v2/spaces":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
				},
				"_links": map[string]string{},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.GetPage("42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedPath != "/api/v2/pages/42" {
		t.Errorf("expected path /api/v2/pages/42, got %s", capturedPath)
	}
	if capturedBodyFormat != "storage" {
		t.Errorf("expected body-format=storage, got %q", capturedBodyFormat)
	}
}

func TestGetPageReturnsFullyPopulatedPage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/pages/42":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      "42",
				"title":   "Project Plan",
				"spaceId": "200",
				"version": map[string]any{"number": 3, "createdAt": "2026-04-10T00:00:00Z", "authorId": "u1"},
				"body": map[string]any{
					"storage": map[string]any{"value": "<p>body content here</p>", "representation": "storage"},
				},
				"_links": map[string]any{"webui": "/wiki/spaces/OPS/pages/42"},
			})
		case "/api/v2/pages/42/labels":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{{"name": "roadmap"}, {"name": "q2"}},
				"_links":  map[string]string{},
			})
		case "/api/v2/spaces":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
					{"id": "200", "key": "OPS", "name": "Operations", "type": "global"},
				},
				"_links": map[string]string{},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	p, err := c.GetPage("42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p == nil {
		t.Fatal("expected a page, got nil")
	}
	if p.ID != "42" {
		t.Errorf("ID = %q, want 42", p.ID)
	}
	if p.Title != "Project Plan" {
		t.Errorf("Title = %q, want Project Plan", p.Title)
	}
	if p.Body.Storage.Value != "<p>body content here</p>" {
		t.Errorf("Body storage value not populated, got %q", p.Body.Storage.Value)
	}
	if p.SpaceID != "200" {
		t.Errorf("SpaceID = %q, want 200", p.SpaceID)
	}
	if p.SpaceKey != "OPS" {
		t.Errorf("SpaceKey = %q, want OPS (resolved from spaceId=200)", p.SpaceKey)
	}
	if len(p.Labels) != 2 {
		t.Fatalf("expected 2 labels, got %d: %v", len(p.Labels), p.Labels)
	}
	gotLabels := map[string]bool{p.Labels[0]: true, p.Labels[1]: true}
	if !gotLabels["roadmap"] || !gotLabels["q2"] {
		t.Errorf("expected labels roadmap, q2; got %v", p.Labels)
	}
}

func TestGetPage404ErrorNamesPageID(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/pages/does-not-exist" {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, `{"errors":[{"title":"Not Found"}]}`)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	_, err := c.GetPage("does-not-exist")
	if err == nil {
		t.Fatal("expected error on 404, got nil")
	}
	if !strings.Contains(err.Error(), "does-not-exist") {
		t.Errorf("error should name the page ID 'does-not-exist', got %v", err)
	}
}

// TestGetPageCachesSpacesLookup ensures two consecutive GetPage calls only
// hit /api/v2/spaces once — the space cache is lazy-loaded and reused.
func TestGetPageCachesSpacesLookup(t *testing.T) {
	var spacesCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/spaces":
			spacesCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
				},
				"_links": map[string]string{},
			})
		case strings.HasPrefix(r.URL.Path, "/api/v2/pages/") && strings.HasSuffix(r.URL.Path, "/labels"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{},
				"_links":  map[string]string{},
			})
		case strings.HasPrefix(r.URL.Path, "/api/v2/pages/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/v2/pages/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      id,
				"title":   "Page " + id,
				"spaceId": "100",
				"version": map[string]any{"number": 1, "createdAt": "2026-04-01T00:00:00Z", "authorId": "a"},
				"body":    map[string]any{"storage": map[string]any{"value": "", "representation": "storage"}},
				"_links":  map[string]any{"webui": "/wiki/spaces/ENG/pages/" + id},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	if _, err := c.GetPage("1"); err != nil {
		t.Fatalf("GetPage(1): %v", err)
	}
	if _, err := c.GetPage("2"); err != nil {
		t.Fatalf("GetPage(2): %v", err)
	}
	if spacesCalls != 1 {
		t.Errorf("expected /spaces to be called exactly once across two GetPage calls, got %d", spacesCalls)
	}
}

// TestGetPageAndListPagesShareSpaceCache ensures that calling ListPages then
// GetPage (or vice versa) only hits /spaces once — T8's helper and T9's
// helper should share the same cache.
func TestGetPageAndListPagesShareSpaceCache(t *testing.T) {
	var spacesCalls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/v2/spaces":
			spacesCalls++
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{
					{"id": "100", "key": "ENG", "name": "Engineering", "type": "global"},
				},
				"_links": map[string]string{},
			})
		case r.URL.Path == "/api/v2/pages":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]any{pageJSON("5", "Five", "100", "2026-04-01T00:00:00Z")},
				"_links":  map[string]string{},
			})
		case strings.HasSuffix(r.URL.Path, "/labels"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"results": []map[string]string{},
				"_links":  map[string]string{},
			})
		case strings.HasPrefix(r.URL.Path, "/api/v2/pages/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/v2/pages/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":      id,
				"title":   "Page " + id,
				"spaceId": "100",
				"version": map[string]any{"number": 1, "createdAt": "2026-04-01T00:00:00Z", "authorId": "a"},
				"body":    map[string]any{"storage": map[string]any{"value": "", "representation": "storage"}},
				"_links":  map[string]any{"webui": ""},
			})
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	// ListPages triggers a /spaces lookup via key→id resolution.
	if _, err := c.ListPages(PageListOpts{SpaceKeys: []string{"ENG"}}); err != nil {
		t.Fatalf("ListPages: %v", err)
	}
	// GetPage triggers an id→key lookup; should hit cache.
	if _, err := c.GetPage("1"); err != nil {
		t.Fatalf("GetPage: %v", err)
	}
	if spacesCalls != 1 {
		t.Errorf("expected /spaces called exactly once (shared cache), got %d", spacesCalls)
	}
}
