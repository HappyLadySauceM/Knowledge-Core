package v1

import "time"

// ArticleRequest describes a draft; expected_revision is required when updating.
// ArticleRequest 描述草稿；更新时必须提供 expected_revision。
type ArticleRequest struct {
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
type SiteRequest struct {
	Avatar       string `json:"avatar"`
	Nickname     string `json:"nickname"`
	Bio          string `json:"bio"`
	Slogan       string `json:"slogan"`
	Subtitle     string `json:"subtitle"`
	Announcement string `json:"announcement"`
	Github       string `json:"github"`
	Website      string `json:"website"`

	Closed bool   `json:"closed"`
	Icon   string `json:"icon"`

	Title             string `json:"title" binding:"required,max=200"`
	Description       string `json:"description" binding:"max=2000"`
	LogoAssetID       string `json:"logo_asset_id"`
	BrandColor        string `json:"brand_color"`
	Theme             string `json:"theme"`
	SEOTitle          string `json:"seo_title"`
	SEODescription    string `json:"seo_description"`
	ShareImageAssetID string `json:"share_image_asset_id"`
	ExpectedVersion   int64  `json:"expected_version" binding:"required,gt=0"`
}
type SiteResponse struct {
	Avatar       string `json:"avatar"`
	Nickname     string `json:"nickname"`
	Bio          string `json:"bio"`
	Slogan       string `json:"slogan"`
	Subtitle     string `json:"subtitle"`
	Announcement string `json:"announcement"`
	Github       string `json:"github"`
	Website      string `json:"website"`

	Closed bool   `json:"closed"`
	Icon   string `json:"icon"`

	Title             string `json:"title"`
	Description       string `json:"description"`
	LogoAssetID       string `json:"logo_asset_id"`
	BrandColor        string `json:"brand_color"`
	Theme             string `json:"theme"`
	SEOTitle          string `json:"seo_title"`
	SEODescription    string `json:"seo_description"`
	ShareImageAssetID string `json:"share_image_asset_id"`
	Version           int64  `json:"version"`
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
