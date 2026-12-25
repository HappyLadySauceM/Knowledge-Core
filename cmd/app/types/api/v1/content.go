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
type SocialLink struct {
	Platform string `json:"platform"`
	Label    string `json:"label"`
	URL      string `json:"url"`
	Enabled  bool   `json:"enabled"`
}
type FooterLink struct {
	Preview bool   `json:"preview,omitempty"`
	Icon    string `json:"icon,omitempty"`
	PageID  string `json:"page_id,omitempty"`
	Hidden  bool   `json:"hidden,omitempty"`
	Group   string `json:"group"`
	Label   string `json:"label"`
	URL     string `json:"url"`
}
type SiteRequest struct {
	Discovery          *Discovery   `json:"discovery,omitempty"`
	FoundedOn          string       `json:"founded_on"`
	RegistrationClosed bool         `json:"registration_closed"`
	IcpNumber          string       `json:"icp_number"`
	PoliceNumber       string       `json:"police_number"`
	Copyright          string       `json:"copyright"`
	Navigation         []FooterLink `json:"navigation"`
	BottomLinks        []FooterLink `json:"bottom_links"`
	SocialLinks        []SocialLink `json:"social_links"`
	FooterLinks        []FooterLink `json:"footer_links"`
	Avatar             string       `json:"avatar"`
	Nickname           string       `json:"nickname"`
	Bio                string       `json:"bio"`
	Slogan             string       `json:"slogan"`
	Subtitle           string       `json:"subtitle"`
	Announcement       string       `json:"announcement"`
	Github             string       `json:"github"`
	Website            string       `json:"website"`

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
	Discovery          *Discovery   `json:"discovery,omitempty"`
	FoundedOn          string       `json:"founded_on"`
	RegistrationClosed bool         `json:"registration_closed"`
	IcpNumber          string       `json:"icp_number"`
	PoliceNumber       string       `json:"police_number"`
	Copyright          string       `json:"copyright"`
	Navigation         []FooterLink `json:"navigation"`
	BottomLinks        []FooterLink `json:"bottom_links"`
	SocialLinks        []SocialLink `json:"social_links"`
	FooterLinks        []FooterLink `json:"footer_links"`
	Avatar             string       `json:"avatar"`
	Nickname           string       `json:"nickname"`
	Bio                string       `json:"bio"`
	Slogan             string       `json:"slogan"`
	Subtitle           string       `json:"subtitle"`
	Announcement       string       `json:"announcement"`
	Github             string       `json:"github"`
	Website            string       `json:"website"`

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

type Discovery struct {
	NoIndex            bool     `json:"no_index"`
	TitleTemplate      string   `json:"title_template"`
	GoogleVerification string   `json:"google_verification"`
	BingVerification   string   `json:"bing_verification"`
	BaiduVerification  string   `json:"baidu_verification"`
	GeoEnabled         bool     `json:"geo_enabled"`
	Entity             string   `json:"entity"`
	Author             string   `json:"author"`
	Expertise          string   `json:"expertise"`
	Introduction       string   `json:"introduction"`
	SameAs             []string `json:"same_as"`
	BlockAI            bool     `json:"block_ai"`
	LLMsEnabled        bool     `json:"llms_enabled"`
	GAEnabled          bool     `json:"ga_enabled"`
	MeasurementID      string   `json:"measurement_id"`
}
