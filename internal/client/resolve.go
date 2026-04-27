package client

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// tinyURLMaxHops caps the number of redirect follows when resolving a
// tiny URL (/wiki/x/<token>). Real-world chains are 1 hop; the cap is a
// safety net against server-side loops.
const tinyURLMaxHops = 5

// numericIDRe matches a pure numeric page ID.
var numericIDRe = regexp.MustCompile(`^\d+$`)

// modernPageURLRe extracts the page ID from a modern or short Confluence
// URL path, e.g. /wiki/spaces/<KEY>/pages/<ID> or
// /wiki/spaces/<KEY>/pages/<ID>/<Title-slug>.
var modernPageURLRe = regexp.MustCompile(`/wiki/spaces/[^/]+/pages/(\d+)(?:/.*)?/?$`)

// displayURLRe extracts the space key and URL-encoded title from a display
// URL path, e.g. /wiki/display/<KEY>/<Title>.
var displayURLRe = regexp.MustCompile(`^/wiki/display/([^/]+)/([^/]+)/?$`)

// ResolvePageID converts a user-supplied identifier into a canonical page
// ID. Accepted input forms, tried in order:
//
//  1. Numeric ID (e.g. "123456") — returned as-is, no network call.
//  2. Modern/short URL (.../wiki/spaces/KEY/pages/ID[/Title]) — ID extracted
//     via regex, no network call.
//  3. Classic URL (.../wiki/pages/viewpage.action?pageId=ID) — ID extracted
//     from query string, no network call.
//  4. Display URL (.../wiki/display/KEY/Title) — title URL-decoded and
//     looked up via the v2 pages API.
//  5. Tiny URL (.../wiki/x/<token>) — followed via HTTP redirect to a
//     canonical URL, which is then resolved recursively. Capped at
//     [tinyURLMaxHops] redirects to protect against loops.
//  6. SPACEKEY:Page Title shorthand — looked up via the v2 pages API.
//
// On unknown format, the returned error names the forms the resolver
// accepts so callers can self-correct.
func (c *Client) ResolvePageID(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", unknownFormatError(input)
	}

	// 1. Numeric ID — fastest, unambiguous, no network.
	if numericIDRe.MatchString(input) {
		return input, nil
	}

	// 2-4. URL forms. Parse once; note whether the input is URL-shaped so we
	// don't later misinterpret "https://..." as a SPACEKEY:Title shorthand
	// (colon shorthand must not swallow unrecognized URLs).
	isURL := false
	if u, err := url.Parse(input); err == nil && u.Scheme != "" && u.Host != "" {
		isURL = true

		// 5. Tiny URL — follow redirect to canonical URL, then resolve.
		if strings.HasPrefix(u.Path, "/wiki/x/") {
			return c.resolveTinyURL(input, tinyURLMaxHops)
		}

		// 2. Modern/short URL.
		if m := modernPageURLRe.FindStringSubmatch(u.Path); m != nil {
			return m[1], nil
		}

		// 3. Classic URL: /wiki/pages/viewpage.action?pageId=<ID>.
		if u.Path == "/wiki/pages/viewpage.action" {
			if id := u.Query().Get("pageId"); id != "" && numericIDRe.MatchString(id) {
				return id, nil
			}
		}

		// 4. Display URL: /wiki/display/<KEY>/<Title>.
		if m := displayURLRe.FindStringSubmatch(u.Path); m != nil {
			spaceKey := m[1]
			// url.PathUnescape handles %XX; replace '+' with space manually
			// because display-URL titles use `+` for spaces per Confluence
			// convention (path-style, not query-style, encoding).
			rawTitle := strings.ReplaceAll(m[2], "+", " ")
			title, err := url.PathUnescape(rawTitle)
			if err != nil {
				return "", fmt.Errorf("decoding display URL title %q: %w", m[2], err)
			}
			return c.findPageByTitle(spaceKey, title)
		}

		// URL-shaped but no recognized Confluence path — fall through to error.
	}

	// 5. SPACEKEY:Page Title shorthand — only when the input is NOT a URL.
	// Otherwise a URL with a scheme (e.g. "https://...") would match on its
	// scheme colon.
	if !isURL {
		if idx := strings.Index(input, ":"); idx > 0 {
			spaceKey := input[:idx]
			title := input[idx+1:]
			// Require a non-empty title and a plausible space key (no slashes,
			// no whitespace).
			if title != "" && !strings.ContainsAny(spaceKey, "/ \t") {
				return c.findPageByTitle(spaceKey, title)
			}
		}
	}

	return "", unknownFormatError(input)
}

// findPageByTitle resolves a (space key, page title) pair to a single page
// ID via the v2 pages API. Returns an error naming the title if no page
// matches.
func (c *Client) findPageByTitle(spaceKey, title string) (string, error) {
	ids, err := c.resolveSpaceKeysToIDs([]string{spaceKey})
	if err != nil {
		return "", err
	}
	if len(ids) == 0 {
		// Defensive — resolveSpaceKeysToIDs should have errored already.
		return "", fmt.Errorf("unknown space key: %s", spaceKey)
	}

	q := url.Values{}
	q.Set("space-id", ids[0])
	q.Set("title", title)
	q.Set("limit", "1")
	path := "/api/v2/pages?" + q.Encode()

	var resp v2ListResponse[Page]
	if err := c.Get(path, &resp); err != nil {
		return "", fmt.Errorf("looking up page %q in space %s: %w", title, spaceKey, err)
	}
	if len(resp.Results) == 0 {
		return "", fmt.Errorf("no page titled %q found in space %s", title, spaceKey)
	}
	return resp.Results[0].ID, nil
}

// resolveTinyURL follows a Confluence tiny URL (/wiki/x/<token>) by
// issuing a redirect-disabled request and reading the Location header.
// The destination is resolved recursively: if it is another tiny URL
// the loop continues (with hopsRemaining decremented); otherwise the
// destination is handed back to ResolvePageID to reuse its URL-shape
// dispatch.
//
// Uses a dedicated http.Client (not c.httpClient) so we can disable
// automatic redirect follow without mutating the main client. No auth
// is attached: Confluence Cloud's /wiki/x/... endpoint returns a 301
// without credentials.
//
// HEAD is preferred for efficiency; if a server returns a non-3xx
// response or an empty Location on HEAD, we retry with GET.
func (c *Client) resolveTinyURL(tinyURL string, hopsRemaining int) (string, error) {
	if hopsRemaining <= 0 {
		return "", fmt.Errorf("tiny URL redirect loop: exceeded %d hops resolving %s", tinyURLMaxHops, tinyURL)
	}

	redirectClient := &http.Client{
		Timeout: c.httpClient.Timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	location, err := fetchRedirectLocation(redirectClient, "HEAD", tinyURL)
	if err != nil {
		// Fall back to GET: some servers don't redirect on HEAD.
		location, err = fetchRedirectLocation(redirectClient, "GET", tinyURL)
		if err != nil {
			return "", fmt.Errorf("following tiny URL %s: %w", tinyURL, err)
		}
	}

	// Resolve Location relative to the tiny URL so relative paths work.
	base, err := url.Parse(tinyURL)
	if err != nil {
		return "", fmt.Errorf("parsing tiny URL %s: %w", tinyURL, err)
	}
	locURL, err := url.Parse(location)
	if err != nil {
		return "", fmt.Errorf("parsing Location header %q: %w", location, err)
	}
	resolved := base.ResolveReference(locURL).String()

	// Chain through another tiny URL without re-entering ResolvePageID,
	// so the hop counter keeps decrementing.
	if parsed, err := url.Parse(resolved); err == nil && strings.HasPrefix(parsed.Path, "/wiki/x/") {
		return c.resolveTinyURL(resolved, hopsRemaining-1)
	}
	return c.ResolvePageID(resolved)
}

// fetchRedirectLocation issues a single request with the given method
// and returns the Location header if the response is a 3xx redirect.
// Non-3xx responses and empty Location headers are reported as errors
// so the caller can decide whether to retry with a different method.
func fetchRedirectLocation(httpClient *http.Client, method, target string) (string, error) {
	req, err := http.NewRequest(method, target, nil)
	if err != nil {
		return "", fmt.Errorf("creating %s request: %w", method, err)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s %s: %w", method, target, err)
	}
	defer func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("expected redirect from %s, got HTTP %d", target, resp.StatusCode)
	}
	location := resp.Header.Get("Location")
	if location == "" {
		return "", fmt.Errorf("redirect from %s missing Location header", target)
	}
	return location, nil
}

// unknownFormatError returns an error that names every accepted input form
// so users can self-correct.
func unknownFormatError(input string) error {
	return fmt.Errorf(
		"unrecognized page identifier %q: expected one of: "+
			"numeric ID (e.g. 123456); "+
			"modern URL (.../wiki/spaces/KEY/pages/ID); "+
			"classic URL (.../wiki/pages/viewpage.action?pageId=ID); "+
			"display URL (.../wiki/display/KEY/Title); "+
			"SPACEKEY:Page Title shorthand",
		input,
	)
}
