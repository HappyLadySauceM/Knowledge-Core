package v1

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
	Title             string   `json:"title"`
	Slug              string   `json:"slug"`
	Body              string   `json:"body"`
	Category          string   `json:"category"`
	Tags              []string `json:"tags"`
	Visibility        string   `json:"visibility"`
	Revision          int64    `json:"revision"`
	PublishedRevision int64    `json:"published_revision"`
}
type PublishRequest struct {
	ExpectedRevision int64 `json:"expected_revision" binding:"required,gt=0"`
}
type ProposalRequest struct {
	Title        string `json:"title" binding:"required,max=200"`
	Body         string `json:"body"`
	BaseRevision int64  `json:"base_revision" binding:"required,gt=0"`
}
type ProposalResponse struct {
	ID           string `json:"id"`
	ArticleID    string `json:"article_id"`
	AuthorID     string `json:"author_id"`
	Title        string `json:"title"`
	Body         string `json:"body"`
	BaseRevision int64  `json:"base_revision"`
	Status       string `json:"status"`
}
type SiteRequest struct {
	Title       string `json:"title" binding:"required,max=200"`
	Description string `json:"description" binding:"max=2000"`
}
