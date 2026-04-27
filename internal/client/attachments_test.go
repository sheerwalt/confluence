package client

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListAttachmentsPaginates(t *testing.T) {
	var call int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		// Expect the initial path to be /api/v2/pages/42/attachments; the
		// _links.next field below sends the second call back through a
		// different query string that we also serve here.
		if !strings.HasPrefix(r.URL.Path, "/api/v2/pages/42/attachments") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		call++
		switch call {
		case 1:
			resp := map[string]any{
				"results": []map[string]any{
					{
						"id":        "att-1",
						"title":     "first.png",
						"mediaType": "image/png",
						"fileSize":  123,
						"_links": map[string]any{
							"download": "/download/attachments/42/first.png?version=1",
						},
					},
				},
				"_links": map[string]any{
					"next": "/api/v2/pages/42/attachments?cursor=next",
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case 2:
			resp := map[string]any{
				"results": []map[string]any{
					{
						"id":        "att-2",
						"title":     "second.pdf",
						"mediaType": "application/pdf",
						"fileSize":  456,
						"_links": map[string]any{
							"download": "/wiki/download/attachments/42/second.pdf?version=1",
						},
					},
				},
				"_links": map[string]any{},
			}
			_ = json.NewEncoder(w).Encode(resp)
		default:
			t.Errorf("unexpected extra call: %d", call)
		}
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	atts, err := c.ListAttachments("42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if call != 2 {
		t.Errorf("expected 2 API calls (pagination), got %d", call)
	}
	if len(atts) != 2 {
		t.Fatalf("expected 2 attachments, got %d", len(atts))
	}

	if atts[0].ID != "att-1" || atts[0].Title != "first.png" ||
		atts[0].MediaType != "image/png" || atts[0].FileSize != 123 {
		t.Errorf("first attachment mismatch: %+v", atts[0])
	}
	if atts[1].ID != "att-2" || atts[1].Title != "second.pdf" ||
		atts[1].MediaType != "application/pdf" || atts[1].FileSize != 456 {
		t.Errorf("second attachment mismatch: %+v", atts[1])
	}

	// DownloadPath must be the resolved path that, when appended to
	// BaseURL, hits the correct Confluence endpoint. Since BaseURL
	// already includes /wiki on Cloud, the DownloadPath must NOT
	// double the prefix.
	if atts[0].DownloadPath != "/wiki/download/attachments/42/first.png?version=1" {
		t.Errorf("att[0].DownloadPath = %q, want %q",
			atts[0].DownloadPath, "/wiki/download/attachments/42/first.png?version=1")
	}
	if atts[1].DownloadPath != "/wiki/download/attachments/42/second.pdf?version=1" {
		t.Errorf("att[1].DownloadPath = %q, want %q",
			atts[1].DownloadPath, "/wiki/download/attachments/42/second.pdf?version=1")
	}
}

func TestListAttachmentsUsesMaxPageSize(t *testing.T) {
	var capturedLimit string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedLimit = r.URL.Query().Get("limit")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{},
			"_links":  map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	if _, err := c.ListAttachments("42"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if capturedLimit != "250" {
		t.Errorf("limit = %q, want %q", capturedLimit, "250")
	}
}

func TestDownloadAttachmentWritesRawBytes(t *testing.T) {
	payload := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0xFF, 0xC0, 0xDE}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/download/attachments/42/x.bin" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	att := Attachment{
		ID:           "a1",
		Title:        "x.bin",
		DownloadPath: "/wiki/download/attachments/42/x.bin",
	}

	var buf bytes.Buffer
	if err := c.DownloadAttachment(att, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !bytes.Equal(buf.Bytes(), payload) {
		t.Errorf("written bytes mismatch:\n got  %x\n want %x", buf.Bytes(), payload)
	}
}

func TestDownloadAttachmentSendsAuthHeader(t *testing.T) {
	var sawAuth string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawAuth = r.Header.Get("Authorization")
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	att := Attachment{DownloadPath: "/wiki/download/attachments/42/x"}

	var buf bytes.Buffer
	if err := c.DownloadAttachment(att, &buf); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("user@test.com:test-token"))
	if sawAuth != want {
		t.Errorf("Authorization header = %q, want %q", sawAuth, want)
	}
}

func TestDownloadAttachment404ReturnsClearError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"attachment gone"}`))
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	att := Attachment{DownloadPath: "/wiki/download/attachments/42/missing"}

	var buf bytes.Buffer
	err := c.DownloadAttachment(att, &buf)
	if err == nil {
		t.Fatal("expected error for 404 download, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "404") {
		t.Errorf("error missing 404 status: %q", msg)
	}
	if !strings.Contains(msg, "attachment gone") {
		t.Errorf("error missing body: %q", msg)
	}
	if !strings.Contains(msg, "confluence API error") {
		t.Errorf("error missing 'confluence API error': %q", msg)
	}
	// Nothing should have been written on an error.
	if buf.Len() != 0 {
		t.Errorf("writer received %d bytes on error; expected 0", buf.Len())
	}
}

// Guard: when the server returns a _links.download that does NOT start
// with /wiki (the documented Cloud v2 behaviour: download links come
// back relative to site root), ListAttachments must prepend /wiki so
// that the stored DownloadPath, when appended to BaseURL (which
// includes /wiki), resolves to the real download URL.
func TestListAttachmentsNormalizesWikiPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []map[string]any{
				{
					"id":        "a",
					"title":     "no-prefix.bin",
					"mediaType": "application/octet-stream",
					"fileSize":  1,
					"_links": map[string]any{
						"download": "/download/attachments/42/no-prefix.bin",
					},
				},
				{
					"id":        "b",
					"title":     "has-prefix.bin",
					"mediaType": "application/octet-stream",
					"fileSize":  2,
					"_links": map[string]any{
						"download": "/wiki/download/attachments/42/has-prefix.bin",
					},
				},
			},
			"_links": map[string]any{},
		})
	}))
	defer server.Close()

	c := newTestClient(server.URL)
	atts, err := c.ListAttachments("42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(atts) != 2 {
		t.Fatalf("want 2 attachments, got %d", len(atts))
	}
	want0 := "/wiki/download/attachments/42/no-prefix.bin"
	want1 := "/wiki/download/attachments/42/has-prefix.bin"
	if atts[0].DownloadPath != want0 {
		t.Errorf("atts[0].DownloadPath = %q, want %q", atts[0].DownloadPath, want0)
	}
	if atts[1].DownloadPath != want1 {
		t.Errorf("atts[1].DownloadPath = %q, want %q", atts[1].DownloadPath, want1)
	}
}

