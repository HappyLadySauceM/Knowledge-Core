package v1

import "time"

// ArticleRequest describes a draft; expected_revision is required when updating.
// ArticleRequest 描述草稿；更新时必须提供 expected_revision。
type ArticleRequest struct {
	SEOTitle       *string `json:"seo_title,omitempty"`
	SEODescription *string `json:"seo_description,omitempty"`
	NoIndex        *bool   `json:"no_index,omitempty"`

	Autosave      bool   `json:"autosave,omitempty"`
	Cover         string `json:"cover"`
	Summary       string `json:"summary"`
	Properties    string `json:"properties,omitempty"`
	CoverPosition string `json:"cover_position"`
	Featured      int    `json:"featured"`
	Closed        bool   `json:"closed"`

	Title            string   `json:"title" binding:"required,max=200"`
	Slug             string   `json:"slug" binding:"required,max=100"`
	Body             string   `json:"body"`
	Category         string   `json:"category"`
	Tags             []string `json:"tags"`
	ExpectedRevision int64    `json:"expected_revision"`
}

type ArticleResponse struct {
	CoverGeneration int64  `json:"cover_generation,omitempty"`
	CoverPublic     bool   `json:"cover_public,omitempty"`
	SEOTitle        string `json:"seo_title"`
	SEODescription  string `json:"seo_description"`
	NoIndex         bool   `json:"no_index"`

	WordCount     int        `json:"word_count"`
	Autosave      bool       `json:"autosave,omitempty"`
	Minutes       int        `json:"minutes"`
	Cover         string     `json:"cover"`
	Summary       string     `json:"summary"`
	Properties    string     `json:"properties,omitempty"`
	CoverPosition string     `json:"cover_position"`
	Featured      int        `json:"featured"`
	Closed        bool       `json:"closed"`
	PublishedAt   *time.Time `json:"published_at"`

	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Slug              string   `json:"slug"`
	Body              string   `json:"body"`
	Category          string   `json:"category"`
	Tags              []string `json:"tags"`
	Revision          int64    `json:"revision"`
	PublishedRevision int64    `json:"published_revision"`
	Version           int64    `json:"version,omitempty"`
}

type PublishRequest struct {
	ExpectedRevision int64 `json:"expected_revision" binding:"required,gt=0"`
}

// VersionRequest protects destructive actions from a stale workspace snapshot.
// VersionRequest 防止过期工作区快照执行破坏性操作。
type VersionRequest struct {
	ExpectedVersion int64 `json:"expected_version" binding:"required,gt=0"`
}

// DeleteRevisionsRequest identifies historical snapshots within a single article.
// DeleteRevisionsRequest 指定同一篇文章下待删除的历史版本。
type DeleteRevisionsRequest struct {
	Revisions []int64 `json:"revisions" binding:"required,min=1,max=500,unique,dive,min=1"`
}
