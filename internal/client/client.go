package client

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/sheerwally/confluence/internal/config"
)

type Client struct {
	cfg        *config.Config
	httpClient *http.Client

	// spacesCache is a lazy-loaded map of space ID → Space, populated on
	// first use by spacesByID. It lets space key↔id resolution (used by
	// both ListPages and GetPage) reuse a single /api/v2/spaces roundtrip
	// per Client instance. The CLI creates one Client per command
	// invocation, so this cache is per-invocation.
	spacesCache  map[string]Space
	spacesLoaded bool
}

func New(cfg *config.Config) *Client {
	return &Client{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 60 * time.Second},
	}
}

// BaseURL returns the configured Confluence base URL (trailing slash
// trimmed). Commands use it to build absolute links for YAML
// front-matter and standalone URL display.
func (c *Client) BaseURL() string {
	return strings.TrimRight(c.cfg.BaseURL, "/")
}

// do is the shared request executor used by Get and getRaw.
//
// Caller builds the *http.Request (URL, method, headers); do handles
// the three concerns shared by every API call:
//
//  1. Basic auth (email + API token) is attached to the request.
//  2. The request is executed via c.httpClient.
//  3. Non-2xx responses are turned into a formatted error containing
//     the status code and response body. On error the response body is
//     drained and closed before returning.
//
// On success the caller is responsible for closing resp.Body. Keeping
// the body open on success is what lets getRaw stream bytes without
// buffering.
func (c *Client) do(req *http.Request) (*http.Response, error) {
	req.SetBasicAuth(c.cfg.Email, c.cfg.APIToken)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("making request: %w", err)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("confluence API error (HTTP %d): %s", resp.StatusCode, string(body))
	}
	return resp, nil
}

// resolveURL builds the full request URL for a given API path.
//
// It handles three cases:
//  1. Absolute URLs (http:// or https://) are used verbatim. This lets
//     the client follow server-supplied links that include the full host.
//  2. If the configured BaseURL ends with /wiki and the path already
//     begins with /wiki/, the duplicate prefix is stripped. Confluence
//     Cloud v2 returns `_links.next` values prefixed with /wiki, and
//     attachment download URLs are also site-relative starting with
//     /wiki — without this, we'd build paths like /wiki/wiki/... and
//     hit Confluence's HTML 404 page instead of the API.
//  3. Otherwise path is appended to BaseURL (with trailing slash on
//     BaseURL trimmed).
func (c *Client) resolveURL(path string) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	base := strings.TrimRight(c.cfg.BaseURL, "/")
	if strings.HasSuffix(base, "/wiki") && strings.HasPrefix(path, "/wiki/") {
		path = path[len("/wiki"):]
	}
	return base + path
}

// Get issues a GET request to path and decodes the JSON response into
// result. If result is nil, the response body is read and discarded on
// a 2xx response. Errors on non-2xx responses are surfaced by do().
func (c *Client) Get(path string, result any) error {
	url := c.resolveURL(path)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}

	if result != nil {
		if err := json.Unmarshal(body, result); err != nil {
			return fmt.Errorf("parsing response: %w", err)
		}
	}
	return nil
}

// getRaw issues a GET request to path and streams the raw response body
// to w. Unlike Get, it does not set Accept: application/json and does
// not attempt to decode the body — intended for binary attachment
// downloads where the content-type is whatever the server decides.
func (c *Client) getRaw(path string, w io.Writer) error {
	url := c.resolveURL(path)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return fmt.Errorf("creating request: %w", err)
	}

	resp, err := c.do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if _, err := io.Copy(w, resp.Body); err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	return nil
}
