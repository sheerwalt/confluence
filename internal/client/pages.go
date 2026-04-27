package client

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// pagesPageSize is the per-request page size for /api/v2/pages.
// Confluence v2 caps `limit` at 250.
const pagesPageSize = 250

// PageListOpts configures ListPages. Filters split into two layers:
//
//   - API-supported (sent as query params): SpaceKeys (resolved to space-id).
//   - Local (applied after fetching): Labels, UpdatedSince, TitleContains.
//
// Limit is applied AFTER local filters — so Limit=5 means "return at most 5
// pages that match all filters", not "stop fetching after 5 API rows".
//
// ParentID, when set, causes a different endpoint to be used
// (/api/v2/pages/{parent}/children) rather than /api/v2/pages.
type PageListOpts struct {
	SpaceKeys     []string
	Labels        []string
	ParentID      string
	UpdatedSince  time.Time
	AuthorEmail   string // TODO: no-op until a /users resolver exists (T8 deferred)
	TitleContains string
	Limit         int // 0 = unlimited
}

// labelsListResult matches the envelope of /api/v2/pages/{id}/labels.
type labelResult struct {
	Name string `json:"name"`
}

// ListPages returns pages matching the supplied filters.
//
// API-level filters: SpaceKeys (resolved to space IDs via ListSpaces, then
// passed as repeated space-id params). ParentID switches to the /children
// endpoint entirely.
//
// Local filters applied after fetching: Labels (intersection — page must
// have ALL requested labels), UpdatedSince (strictly after), TitleContains
// (case-insensitive substring). Labels require a per-page
// /api/v2/pages/{id}/labels fetch (sequential; no concurrency by design).
//
// AuthorEmail is currently a no-op — v2 does not filter by author and Page
// only carries AuthorID (an accountId). A future task will add a user
// lookup to map email → accountId.
//
// Limit applies AFTER all filters. Limit=0 returns everything.
func (c *Client) ListPages(opts PageListOpts) ([]Page, error) {
	// 1. Resolve SpaceKeys -> IDs if any requested.
	var spaceIDs []string
	if len(opts.SpaceKeys) > 0 {
		ids, err := c.resolveSpaceKeysToIDs(opts.SpaceKeys)
		if err != nil {
			return nil, err
		}
		spaceIDs = ids
	}

	// 2. Pick endpoint: /children if ParentID set, else /pages.
	var initialPath string
	if opts.ParentID != "" {
		q := url.Values{}
		q.Set("limit", strconv.Itoa(pagesPageSize))
		initialPath = "/api/v2/pages/" + url.PathEscape(opts.ParentID) + "/children?" + q.Encode()
	} else {
		q := url.Values{}
		q.Set("limit", strconv.Itoa(pagesPageSize))
		for _, id := range spaceIDs {
			q.Add("space-id", id)
		}
		initialPath = "/api/v2/pages?" + q.Encode()
	}

	// 3. Fetch all pages via pagination — do NOT cap at opts.Limit here;
	//    Limit applies after local filters.
	raw, err := c.fetchAllPages(initialPath)
	if err != nil {
		return nil, err
	}

	// 3a. Resolve SpaceKey on each page via the shared cache. v2 list
	//     responses return spaceId but not spaceKey, so without this the
	//     SPACE column would render empty for list commands.
	if len(raw) > 0 {
		spaces, err := c.spacesByID()
		if err != nil {
			return nil, fmt.Errorf("resolving space keys: %w", err)
		}
		for i := range raw {
			if s, ok := spaces[raw[i].SpaceID]; ok {
				raw[i].SpaceKey = s.Key
			}
		}
	}

	// 4. Enrich with labels if labels filter requested OR if caller needs
	//    them returned. For T8 we only enrich when the filter needs it —
	//    keeps the label endpoint call count minimal.
	needLabels := len(opts.Labels) > 0
	if needLabels {
		for i := range raw {
			labels, err := c.fetchLabels(raw[i].ID)
			if err != nil {
				return nil, fmt.Errorf("fetching labels for page %s: %w", raw[i].ID, err)
			}
			raw[i].Labels = labels
		}
	}

	// 5. Apply local filters.
	filtered := make([]Page, 0, len(raw))
	for _, p := range raw {
		if !matchLabels(p.Labels, opts.Labels) {
			continue
		}
		if !opts.UpdatedSince.IsZero() && !pageUpdatedAfter(p, opts.UpdatedSince) {
			continue
		}
		if opts.TitleContains != "" &&
			!strings.Contains(strings.ToLower(p.Title), strings.ToLower(opts.TitleContains)) {
			continue
		}
		// AuthorEmail intentionally ignored — see doc comment above.
		filtered = append(filtered, p)
	}

	// 6. Apply Limit AFTER filters.
	if opts.Limit > 0 && len(filtered) > opts.Limit {
		filtered = filtered[:opts.Limit]
	}
	return filtered, nil
}

// fetchAllPages walks the v2 pagination cursor starting at `path`.
func (c *Client) fetchAllPages(path string) ([]Page, error) {
	var all []Page
	for path != "" {
		var page v2ListResponse[Page]
		if err := c.Get(path, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Results...)
		path = page.Links.Next
	}
	return all, nil
}

// fetchLabels returns the label names for a page via /api/v2/pages/{id}/labels.
func (c *Client) fetchLabels(pageID string) ([]string, error) {
	path := "/api/v2/pages/" + url.PathEscape(pageID) + "/labels"
	var out []string
	for path != "" {
		var resp v2ListResponse[labelResult]
		if err := c.Get(path, &resp); err != nil {
			return nil, err
		}
		for _, r := range resp.Results {
			out = append(out, r.Name)
		}
		path = resp.Links.Next
	}
	return out, nil
}

// spacesByID lazily loads /api/v2/spaces (including personal spaces, so
// we cache the full visible set) and returns a map keyed by space ID.
// Subsequent calls return the cached map; the underlying API call happens
// at most once per Client instance.
func (c *Client) spacesByID() (map[string]Space, error) {
	if c.spacesLoaded {
		return c.spacesCache, nil
	}
	spaces, err := c.ListSpaces(true)
	if err != nil {
		return nil, err
	}
	cache := make(map[string]Space, len(spaces))
	for _, s := range spaces {
		cache[s.ID] = s
	}
	c.spacesCache = cache
	c.spacesLoaded = true
	return c.spacesCache, nil
}

// spaceKeyByID returns the space key for the given space ID, using the
// shared space cache. Returns an error if the ID is not found.
func (c *Client) spaceKeyByID(id string) (string, error) {
	spaces, err := c.spacesByID()
	if err != nil {
		return "", fmt.Errorf("resolving space id: %w", err)
	}
	s, ok := spaces[id]
	if !ok {
		return "", fmt.Errorf("unknown space id: %s", id)
	}
	return s.Key, nil
}

// resolveSpaceKeysToIDs returns the IDs matching the requested keys,
// preserving the order of `keys`. Returns an error naming any unknown keys.
// Uses the shared spaces cache so repeated calls don't re-hit the API.
func (c *Client) resolveSpaceKeysToIDs(keys []string) ([]string, error) {
	spaces, err := c.spacesByID()
	if err != nil {
		return nil, fmt.Errorf("resolving space keys: %w", err)
	}
	byKey := make(map[string]string, len(spaces))
	for _, s := range spaces {
		byKey[s.Key] = s.ID
	}
	ids := make([]string, 0, len(keys))
	var missing []string
	for _, k := range keys {
		id, ok := byKey[k]
		if !ok {
			missing = append(missing, k)
			continue
		}
		ids = append(ids, id)
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("unknown space key(s): %s", strings.Join(missing, ", "))
	}
	return ids, nil
}

// GetPage fetches a single page by ID, including its storage-format body
// and labels, with SpaceKey resolved via the shared space cache.
//
// Three API calls are made: GET /api/v2/pages/{id}?body-format=storage,
// GET /api/v2/pages/{id}/labels, and (on first use of this Client) GET
// /api/v2/spaces for the key cache.
func (c *Client) GetPage(id string) (*Page, error) {
	q := url.Values{}
	q.Set("body-format", "storage")
	path := "/api/v2/pages/" + url.PathEscape(id) + "?" + q.Encode()

	var p Page
	if err := c.Get(path, &p); err != nil {
		return nil, fmt.Errorf("fetching page %s: %w", id, err)
	}

	labels, err := c.fetchLabels(id)
	if err != nil {
		return nil, fmt.Errorf("fetching labels for page %s: %w", id, err)
	}
	p.Labels = labels

	if p.SpaceID != "" {
		key, err := c.spaceKeyByID(p.SpaceID)
		if err != nil {
			return nil, fmt.Errorf("resolving space key for page %s: %w", id, err)
		}
		p.SpaceKey = key
	}

	return &p, nil
}

// matchLabels returns true if page's labels contain every required label.
// Empty `required` is always a match.
func matchLabels(pageLabels, required []string) bool {
	if len(required) == 0 {
		return true
	}
	have := make(map[string]struct{}, len(pageLabels))
	for _, l := range pageLabels {
		have[l] = struct{}{}
	}
	for _, r := range required {
		if _, ok := have[r]; !ok {
			return false
		}
	}
	return true
}

// pageUpdatedAfter reports whether the page's most recent modification
// (Version.CreatedAt, falling back to top-level CreatedAt) is strictly
// after cutoff.
func pageUpdatedAfter(p Page, cutoff time.Time) bool {
	ts := p.Version.CreatedAt
	if ts.IsZero() {
		ts = p.CreatedAt
	}
	return ts.After(cutoff)
}
