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
type Site struct {
	Avatar       string `json:"avatar"`
	Nickname     string `json:"nickname"`
	Bio          string `json:"bio"`
	Slogan       string `json:"slogan"`
	Subtitle     string `json:"subtitle"`
	Announcement string `json:"announcement"`
	Github       string `json:"github"`
	Website      string `json:"website"`

	Closed bool
	Icon   string

	Title, Description, LogoAssetID, BrandColor, Theme, SEOTitle, SEODescription, ShareImageAssetID string
	Version                                                                                         int64
}
type Repository interface {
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
	Revision(context.Context, string, string, int64) (ArticleView, error)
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
	Overview(context.Context, string) (Dashboard, error)
	CommentPage(context.Context, string, string, int, int) ([]Comment, int64, error)
	Browse(context.Context, ArticleQuery, bool, string) ([]ArticleView, error)
	BlogRepository
	Published(context.Context, string, int, int) ([]ArticleView, error)
	PublishedBySlug(context.Context, string) (ArticleView, error)
	Site(context.Context) (Site, error)
}
