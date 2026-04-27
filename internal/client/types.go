package client

import "time"

// v2ListResponse is the generic envelope returned by Confluence v2 list
// endpoints (e.g. /api/v2/spaces, /api/v2/pages). Results carries the
// page of items, and Links.Next — when non-empty — is a relative path to
// the next page of results.
type v2ListResponse[T any] struct {
	Results []T `json:"results"`
	Links   struct {
		Next string `json:"next"`
	} `json:"_links"`
}

type Space struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	Type string `json:"type"`
}

type Page struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	SpaceID   string    `json:"spaceId"`
	SpaceKey  string    `json:"-"` // resolved by caller
	ParentID  string    `json:"parentId,omitempty"`
	AuthorID  string    `json:"authorId,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	Version   struct {
		Number    int       `json:"number"`
		CreatedAt time.Time `json:"createdAt"`
		AuthorID  string    `json:"authorId"`
	} `json:"version"`
	Body struct {
		Storage struct {
			Value          string `json:"value"`
			Representation string `json:"representation"`
		} `json:"storage"`
	} `json:"body"`
	Labels []string `json:"-"` // populated separately from /labels endpoint
	Links  struct {
		WebUI string `json:"webui"`
	} `json:"_links"`
}
