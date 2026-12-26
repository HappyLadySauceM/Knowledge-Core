package v1

import "time"

type PageFields struct {
	NoIndex        *bool  `json:"no_index,omitempty"`
	Title          string `json:"title"`
	Slug           string `json:"slug"`
	Format         string `json:"format"`
	Layout         string `json:"layout"`
	Source         string `json:"source"`
	SEOTitle       string `json:"seo_title,omitempty"`
	SEODescription string `json:"seo_description,omitempty"`
}

type PageResponse struct {
	PageFields
	ID                string    `json:"id"`
	Revision          int64     `json:"revision"`
	PublishedRevision int64     `json:"published_revision,omitempty"`
	Version           int64     `json:"version,omitempty"`
	CreatedAt         time.Time `json:"created_at"`
}

type PageSaveRequest struct {
	PageFields
	Version int64 `json:"version,omitempty"`
}

type PageActionRequest struct {
	Version  int64 `json:"version"`
	Revision int64 `json:"revision,omitempty"`
}
