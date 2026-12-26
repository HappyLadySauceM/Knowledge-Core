package v1

type SocialLink struct {
	Platform string `json:"platform"`
	Label    string `json:"label"`
	URL      string `json:"url"`
	Enabled  bool   `json:"enabled"`
}

type SidebarFields struct {
	ID          string   `json:"id"`
	Type        string   `json:"type"`
	Title       string   `json:"title,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Background  string   `json:"background,omitempty"`
	Color       string   `json:"color,omitempty"`
	EndColor    string   `json:"end_color,omitempty"`
	Image       string   `json:"image,omitempty"`
	Avatar      string   `json:"avatar,omitempty"`
	Nickname    string   `json:"nickname,omitempty"`
	Bio         string   `json:"bio,omitempty"`
	Github      string   `json:"github,omitempty"`
	Website     string   `json:"website,omitempty"`
	Button      string   `json:"button,omitempty"`
	URL         string   `json:"url,omitempty"`
	Sort        string   `json:"sort,omitempty"`
	Category    string   `json:"category,omitempty"`
	Markdown    string   `json:"markdown,omitempty"`
	Alt         string   `json:"alt,omitempty"`
	Disabled    bool     `json:"disabled,omitempty"`
	MobileOnly  bool     `json:"mobile_only,omitempty"`
	DesktopOnly bool     `json:"desktop_only,omitempty"`
	Custom      bool     `json:"custom,omitempty"`
	Yearly      bool     `json:"yearly,omitempty"`
	ShowDate    bool     `json:"show_date,omitempty"`
	Limit       int      `json:"limit,omitempty"`
	Exclude     []string `json:"exclude,omitempty"`
	Hide        []string `json:"hide,omitempty"`
	Tags        []string `json:"tags,omitempty"`
}

type SidebarLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

type SidebarItem struct {
	SidebarFields
	Links []SidebarLink `json:"links,omitempty"`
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
	Discovery          *Discovery    `json:"discovery,omitempty"`
	FoundedOn          string        `json:"founded_on"`
	HomeAnimations     *bool         `json:"home_animations"`
	RegistrationClosed bool          `json:"registration_closed"`
	IcpNumber          string        `json:"icp_number"`
	PoliceNumber       string        `json:"police_number"`
	Copyright          string        `json:"copyright"`
	Sidebar            []SidebarItem `json:"sidebar"`
	Navigation         []FooterLink  `json:"navigation"`
	BottomLinks        []FooterLink  `json:"bottom_links"`
	SocialLinks        []SocialLink  `json:"social_links"`
	FooterLinks        []FooterLink  `json:"footer_links"`
	Avatar             string        `json:"avatar"`
	Nickname           string        `json:"nickname"`
	Bio                string        `json:"bio"`
	Slogan             string        `json:"slogan"`
	Subtitle           string        `json:"subtitle"`
	Announcement       string        `json:"announcement"`
	Github             string        `json:"github"`
	Website            string        `json:"website"`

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
	Discovery          *Discovery    `json:"discovery,omitempty"`
	FoundedOn          string        `json:"founded_on"`
	HomeAnimations     *bool         `json:"home_animations"`
	RegistrationClosed bool          `json:"registration_closed"`
	IcpNumber          string        `json:"icp_number"`
	PoliceNumber       string        `json:"police_number"`
	Copyright          string        `json:"copyright"`
	Sidebar            []SidebarItem `json:"sidebar"`
	Navigation         []FooterLink  `json:"navigation"`
	BottomLinks        []FooterLink  `json:"bottom_links"`
	SocialLinks        []SocialLink  `json:"social_links"`
	FooterLinks        []FooterLink  `json:"footer_links"`
	Avatar             string        `json:"avatar"`
	Nickname           string        `json:"nickname"`
	Bio                string        `json:"bio"`
	Slogan             string        `json:"slogan"`
	Subtitle           string        `json:"subtitle"`
	Announcement       string        `json:"announcement"`
	Github             string        `json:"github"`
	Website            string        `json:"website"`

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
