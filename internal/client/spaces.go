package client

import (
	"net/url"
	"strconv"
)

// spacesPageSize is the per-request page size for /api/v2/spaces.
// Confluence v2 caps `limit` at 250.
const spacesPageSize = 250

// ListSpaces returns all spaces visible to the configured user, following
// `_links.next` pagination cursors until exhausted.
//
// When includePersonal is false, only global spaces are requested (`type=global`).
// When true, the type filter is omitted so personal spaces are included too.
func (c *Client) ListSpaces(includePersonal bool) ([]Space, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(spacesPageSize))
	if !includePersonal {
		q.Set("type", "global")
	}
	path := "/api/v2/spaces?" + q.Encode()

	var all []Space
	for path != "" {
		var page v2ListResponse[Space]
		if err := c.Get(path, &page); err != nil {
			return nil, err
		}
		all = append(all, page.Results...)
		path = page.Links.Next
	}
	return all, nil
}
