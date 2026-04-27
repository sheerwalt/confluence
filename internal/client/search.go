package client

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// searchPageSize is the per-request page size for the v1 content search
// endpoint. The v1 API caps results at 25 per call by default — we send
// it explicitly so behavior is deterministic regardless of server default.
const searchPageSize = 25

// v1SearchResponse matches the shape of a v1
// /rest/api/content/search response page. Unlike v2 list endpoints, v1
// paginates via numeric start/limit/totalSize rather than an opaque
// cursor. The _links.next field exists but we drive pagination from
// start+limit < totalSize for determinism.
type v1SearchResponse struct {
	Results   []v1SearchResult `json:"results"`
	Start     int              `json:"start"`
	Limit     int              `json:"limit"`
	Size      int              `json:"size"`
	TotalSize int              `json:"totalSize"`
}

// v1SearchResult mirrors the v1 content shape — it differs from the v2
// Page shape in several places (space is nested with key+id+name;
// version.when instead of version.createdAt; version.by.accountId
// instead of version.authorId). We decode into this intermediate struct
// then translate to the shared Page type.
type v1SearchResult struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
	Space struct {
		Key  string `json:"key"`
		ID   any    `json:"id"` // v1 can send int or string; decode as any
		Name string `json:"name"`
	} `json:"space"`
	Version struct {
		Number int    `json:"number"`
		When   string `json:"when"`
		By     struct {
			AccountID string `json:"accountId"`
		} `json:"by"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"storage"`
	} `json:"body"`
	Links struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}

// Search runs a CQL query against the v1 /rest/api/content/search
// endpoint and returns the matching pages mapped into the shared Page
// type. The v1 API is used because v2 does not expose CQL search.
//
// limit bounds the total number of results returned; limit=0 means
// unlimited (fetch until totalSize is reached). The API is paginated
// with 25 results per call; when limit is smaller than 25 we still make
// a single full-page call and truncate the slice (saves round trips and
// matches the ListPages "limit applies after" convention).
//
// expand=body.storage,version,space ensures the v1 response carries
// enough data that each result is roughly equivalent to a v2 page
// fetch.
func (c *Client) Search(cql string, limit int) ([]Page, error) {
	var out []Page
	start := 0
	for {
		q := url.Values{}
		q.Set("cql", cql)
		q.Set("start", strconv.Itoa(start))
		q.Set("limit", strconv.Itoa(searchPageSize))
		q.Set("expand", "body.storage,version,space")
		path := "/rest/api/content/search?" + q.Encode()

		var resp v1SearchResponse
		if err := c.Get(path, &resp); err != nil {
			return nil, fmt.Errorf("cql search: %w", err)
		}

		for _, r := range resp.Results {
			out = append(out, mapV1ToPage(r))
			if limit > 0 && len(out) >= limit {
				return out[:limit], nil
			}
		}

		// Pagination: stop when we've reached totalSize or when the
		// server returned an empty page (defensive — covers servers
		// that don't populate totalSize correctly).
		start += searchPageSize
		if len(resp.Results) == 0 || start >= resp.TotalSize {
			break
		}
	}
	return out, nil
}

// mapV1ToPage translates a v1 search result into the shared Page type.
// The v1 field names differ from v2 in several places (see v1SearchResult
// comments); this function is the single point where that translation
// happens.
func mapV1ToPage(r v1SearchResult) Page {
	var p Page
	p.ID = r.ID
	p.Title = r.Title
	p.SpaceKey = r.Space.Key
	p.SpaceID = anyToString(r.Space.ID)
	p.Version.Number = r.Version.Number
	p.Version.AuthorID = r.Version.By.AccountID
	if t, err := time.Parse(time.RFC3339, r.Version.When); err == nil {
		p.Version.CreatedAt = t
	}
	p.Body.Storage.Value = r.Body.Storage.Value
	p.Body.Storage.Representation = r.Body.Storage.Representation
	p.Links.WebUI = r.Links.WebUI
	return p
}

// anyToString coerces an interface value (string or numeric) into its
// string form. v1's space.id is documented as numeric but some deployments
// return strings — handle both without failing the decode.
func anyToString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		// json.Unmarshal decodes numbers into float64 by default.
		return strconv.FormatInt(int64(x), 10)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	default:
		return fmt.Sprintf("%v", x)
	}
}
