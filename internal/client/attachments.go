package client

import (
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
)

// attachmentsPageSize is the per-request page size for
// /api/v2/pages/{id}/attachments. Confluence v2 caps `limit` at 250.
const attachmentsPageSize = 250

// Attachment is the flat representation of a Confluence attachment
// returned by v2 list endpoints. DownloadPath is populated at decode
// time from _links.download and is always normalized to a path that,
// when appended to Config.BaseURL, hits the actual download endpoint.
type Attachment struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	MediaType    string `json:"mediaType"`
	FileSize     int64  `json:"fileSize"`
	DownloadPath string `json:"-"` // resolved from _links.download
}

// v2Attachment mirrors the JSON shape of a single attachment as
// returned by /api/v2/pages/{id}/attachments. We decode into this
// intermediate so we can capture _links.download — which lives on a
// nested anonymous struct — and then map to the flat Attachment type.
type v2Attachment struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	MediaType string `json:"mediaType"`
	FileSize  int64  `json:"fileSize"`
	Links     struct {
		Download string `json:"download"`
	} `json:"_links"`
}

// ListAttachments returns every attachment on the given page, following
// the v2 `_links.next` cursor until exhausted.
//
// DownloadPath on each result is normalized so that it can be appended
// directly to Config.BaseURL (which includes the `/wiki` prefix on
// Confluence Cloud). Empirically, Cloud v2 may return download links
// either with or without the `/wiki` prefix; we defensively prepend it
// when absent so downstream callers can always do `BaseURL +
// DownloadPath`.
func (c *Client) ListAttachments(pageID string) ([]Attachment, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(attachmentsPageSize))
	path := "/api/v2/pages/" + url.PathEscape(pageID) + "/attachments?" + q.Encode()

	var all []Attachment
	for path != "" {
		var page v2ListResponse[v2Attachment]
		if err := c.Get(path, &page); err != nil {
			return nil, fmt.Errorf("listing attachments for page %s: %w", pageID, err)
		}
		for _, r := range page.Results {
			all = append(all, mapV2Attachment(r))
		}
		path = page.Links.Next
	}
	return all, nil
}

// DownloadAttachment streams the attachment's bytes to w, using the
// DownloadPath captured by ListAttachments. Auth and status-code
// checking are handled inside getRaw; a 404 surfaces as a "confluence
// API error (HTTP 404): ..." error from the shared do() helper.
func (c *Client) DownloadAttachment(a Attachment, w io.Writer) error {
	if a.DownloadPath == "" {
		return fmt.Errorf("attachment %q has no download path", a.ID)
	}
	return c.getRaw(a.DownloadPath, w)
}

// mapV2Attachment flattens the nested v2 payload into Attachment.
// It also normalizes the download link to always include the `/wiki`
// prefix — see ListAttachments doc comment for rationale.
func mapV2Attachment(r v2Attachment) Attachment {
	return Attachment{
		ID:           r.ID,
		Title:        r.Title,
		MediaType:    r.MediaType,
		FileSize:     r.FileSize,
		DownloadPath: normalizeDownloadPath(r.Links.Download),
	}
}

// normalizeDownloadPath ensures the returned path starts with `/wiki`
// so it can be appended directly to a BaseURL that already includes
// the `/wiki` prefix (the standard Confluence Cloud form). If the
// server-supplied path is empty or already prefixed, it's returned
// unchanged.
func normalizeDownloadPath(p string) string {
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "/wiki/") || p == "/wiki" {
		return p
	}
	// Absolute URLs (http(s)://...) are passed through untouched —
	// the caller (getRaw) would currently mis-handle these since it
	// unconditionally prepends BaseURL, but we preserve the value
	// rather than silently mangling it. In practice v2 returns
	// relative paths.
	if strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://") {
		return p
	}
	if strings.HasPrefix(p, "/") {
		return "/wiki" + p
	}
	return "/wiki/" + p
}
