package v1

import "time"

// ArticleRequest describes a draft; expected_revision is required when updating.
// ArticleRequest 描述草稿；更新时必须提供 expected_revision。
type ArticleRequest struct {
	Title            string   `json:"title" binding:"required,max=200"`
	Slug             string   `json:"slug" binding:"required,max=100"`
	Body             string   `json:"body"`
	Category         string   `json:"category"`
	Tags             []string `json:"tags"`
	Visibility       string   `json:"visibility"`
	ExpectedRevision int64    `json:"expected_revision"`
}
type ArticleResponse struct {
	ID                string   `json:"id"`
	OrganizationID    string   `json:"organization_id"`
	OwnerID           string   `json:"owner_id"`
	EditorID          string   `json:"editor_id,omitempty"`
	EditorAgentID     string   `json:"editor_agent_id,omitempty"`
	Title             string   `json:"title"`
	Slug              string   `json:"slug"`
	Body              string   `json:"body"`
	Category          string   `json:"category"`
	Tags              []string `json:"tags"`
	Visibility        string   `json:"visibility"`
	Revision          int64    `json:"revision"`
	PublishedRevision int64    `json:"published_revision"`
	Version           int64    `json:"version,omitempty"`
}
type PublishRequest struct {
	ExpectedRevision int64 `json:"expected_revision" binding:"required,gt=0"`
}
type ProposalRequest struct {
	Category     *string   `json:"category"`
	Tags         *[]string `json:"tags"`
	Title        string    `json:"title" binding:"required,max=200"`
	Body         string    `json:"body"`
	BaseRevision int64     `json:"base_revision" binding:"required,gt=0"`
}
type ProposalResponse struct {
	Category        *string    `json:"category,omitempty"`
	Tags            *[]string  `json:"tags,omitempty"`
	ID              string     `json:"id"`
	ArticleID       string     `json:"article_id"`
	AuthorID        string     `json:"author_id"`
	AgentID         string     `json:"agent_id,omitempty"`
	Title           string     `json:"title"`
	Body            string     `json:"body"`
	BaseRevision    int64      `json:"base_revision"`
	Status          string     `json:"status"`
	ReviewedBy      string     `json:"reviewed_by,omitempty"`
	ReviewedAt      *time.Time `json:"reviewed_at,omitempty"`
	RejectionReason string     `json:"rejection_reason,omitempty"`
}
type SiteRequest struct {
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
type RejectProposalRequest struct {
	Reason string `json:"reason" binding:"required"`
}
