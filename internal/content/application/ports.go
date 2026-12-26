// Package application coordinates authorized blog use cases.
// Package application 编排经过授权的博客用例。
package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"time"
)

var ErrInvalid = domain.ErrInvalid
var ErrConflict = domain.ErrConflict
var ErrForbidden = domain.ErrForbidden
var ErrNotFound = domain.ErrNotFound

// ArticleView is a detached result; it contains no persistence model.
// ArticleView 是独立结果，不包含持久化模型。
type ArticleView struct {
	BodyLength     int
	SEOTitle       string
	SEODescription string
	NoIndex        bool

	Autosave       bool
	Cover, Summary string
	Properties     string
	CoverPosition  string
	Featured       int
	Closed         bool
	PublishedAt    *time.Time

	SourceGroups                                                                   []string
	ID, OrganizationID, OwnerID, EditorID, Title, Slug, Body, Category, Visibility string
	Tags                                                                           []string
	Revision, PublishedRevision, Version                                           int64
}
type ArticleCommand struct {
	SEOTitle       *string
	SEODescription *string
	NoIndex        *bool

	Autosave       bool
	Cover, Summary string
	Properties     string
	CoverPosition  string
	Featured       int
	Closed         bool

	SourceGroups                                                         []string
	ActorID, OrganizationID, ID, Title, Slug, Body, Category, Visibility string
	Tags                                                                 []string
	ExpectedRevision                                                     int64
}
type ArticleQuery struct {
	Directory                         bool
	Compact                           bool
	Revision                          int64
	Sort                              string
	ReadableGroups                    []string
	ActorID, OrganizationID, ID, Role string
	Search, Category, Tag, Status     string
	Offset, Limit                     int
}
type PublishCommand struct {
	ActorID, OrganizationID, ID       string
	ExpectedRevision, ExpectedVersion int64
}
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
	Group   string `json:"group,omitempty"`
	Label   string `json:"label"`
	URL     string `json:"url,omitempty"`
}
type Site struct {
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

	Closed bool
	Icon   string

	Title, Description, LogoAssetID, BrandColor, Theme, SEOTitle, SEODescription, ShareImageAssetID string
	Version                                                                                         int64
}
type ResourceTitles struct{ Articles, Pages map[string]string }

type Repository interface {
	Titles(context.Context, string, []string, []string) (ResourceTitles, error)
	PageRepository
	SourceGroups(context.Context, string, string, string) ([]string, error)
	AddSources(context.Context, string, string, string, []string) error
	Load(context.Context, string, string) (domain.Article, error)
	Inspect(context.Context, string, string) (domain.Article, error)
	Insert(context.Context, domain.Article) error
	Save(context.Context, domain.Article, domain.ArticleState) error
	Delete(context.Context, string, string, int64) error
	CountArticles(context.Context, ArticleQuery) (int64, error)
	List(context.Context, ArticleQuery) ([]ArticleView, error)
	DeleteRevisions(context.Context, string, string, []int64) error
	Revisions(context.Context, ArticleQuery) ([]ArticleView, error)
	SaveSite(context.Context, Site) error
	Site(context.Context) (Site, error)
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Transaction struct {
	Media       media.References
	Audit       AuditWriter
	Articles    Repository
	Memberships organization.MembershipReader
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type PublicReader interface {
	PublicPages
	Overview(context.Context, string) (Dashboard, error)
	CommentPage(context.Context, string, string, int, int) ([]Comment, int64, error)
	Browse(context.Context, ArticleQuery, bool, string) ([]ArticleView, error)
	BlogRepository
	Published(context.Context, string, int, int) ([]ArticleView, error)
	PublishedBySlug(context.Context, string) (ArticleView, error)
	Site(context.Context) (Site, error)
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
