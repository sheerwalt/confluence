package client

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/sheerwally/confluence/internal/config"
)

func TestListSpacesSinglePage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/spaces" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{
			"results": [
				{"id": "1", "key": "ENG", "name": "Engineering", "type": "global"},
				{"id": "2", "key": "OPS", "name": "Operations", "type": "global"}
			],
			"_links": {}
		}`))
	}))
	defer server.Close()

	c := New(&config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})

	spaces, err := c.ListSpaces(false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(spaces) != 2 {
		t.Fatalf("expected 2 spaces, got %d", len(spaces))
	}
	if spaces[0].Key != "ENG" || spaces[1].Key != "OPS" {
		t.Errorf("unexpected spaces: %+v", spaces)
	}
}

func TestListSpacesMultiPage(t *testing.T) {
	var callCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.Header().Set("Content-Type", "application/json")

		cursor := r.URL.Query().Get("cursor")
		switch cursor {
		case "":
			// first page — no cursor
			resp := map[string]any{
				"results": []map[string]string{
					{"id": "1", "key": "A", "name": "Alpha", "type": "global"},
					{"id": "2", "key": "B", "name": "Bravo", "type": "global"},
				},
				"_links": map[string]string{
					"next": "/api/v2/spaces?cursor=abc",
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case "abc":
			// second page
			resp := map[string]any{
				"results": []map[string]string{
					{"id": "3", "key": "C", "name": "Charlie", "type": "global"},
				},
				"_links": map[string]string{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Errorf("unexpected cursor: %s", cursor)
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	c := New(&config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})

	spaces, err := c.ListSpaces(false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if callCount != 2 {
		t.Errorf("expected 2 HTTP calls, got %d", callCount)
	}
	if len(spaces) != 3 {
		t.Fatalf("expected 3 spaces across pages, got %d: %+v", len(spaces), spaces)
	}
	gotKeys := []string{spaces[0].Key, spaces[1].Key, spaces[2].Key}
	wantKeys := []string{"A", "B", "C"}
	for i := range wantKeys {
		if gotKeys[i] != wantKeys[i] {
			t.Errorf("page aggregation order wrong: got %v, want %v", gotKeys, wantKeys)
			break
		}
	}
}

func TestListSpacesIncludePersonalFalseSendsTypeGlobal(t *testing.T) {
	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results": [], "_links": {}}`))
	}))
	defer server.Close()

	c := New(&config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})

	if _, err := c.ListSpaces(false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := capturedQuery.Get("type"); got != "global" {
		t.Errorf("type param = %q, want %q", got, "global")
	}
}

func TestListSpacesIncludePersonalTrueOmitsType(t *testing.T) {
	var capturedQuery url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedQuery = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"results": [], "_links": {}}`))
	}))
	defer server.Close()

	c := New(&config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})

	if _, err := c.ListSpaces(true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, present := capturedQuery["type"]; present {
		t.Errorf("type param should be absent when includePersonal=true, got %v", capturedQuery["type"])
	}
}

func TestListSpacesNon2xxReturnsError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"errors":[{"title":"boom"}]}`)
	}))
	defer server.Close()

	c := New(&config.Config{
		BaseURL:  server.URL,
		Email:    "user@test.com",
		APIToken: "test-token",
	})

	_, err := c.ListSpaces(false)
	if err == nil {
		t.Fatal("expected error on 500 response, got nil")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error should mention status 500: %v", err)
	}
}
