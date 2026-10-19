// Package application coordinates authorized blog use cases.
// Package application 编排经过授权的博客用例。
package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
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
	SourceGroups                                                                                  []string
	ID, OrganizationID, OwnerID, EditorID, EditorAgentID, Title, Slug, Body, Category, Visibility string
	Tags                                                                                          []string
	Revision, PublishedRevision, Version                                                          int64
}
type ArticleCommand struct {
	SourceGroups                                                                  []string
	ActorID, AgentID, OrganizationID, ID, Title, Slug, Body, Category, Visibility string
	Tags                                                                          []string
	ExpectedRevision                                                              int64
}
type ArticleQuery struct {
	ReadableGroups                    []string
	ActorID, OrganizationID, ID, Role string
	Search, Category, Tag, Status     string
	Offset, Limit                     int
}
type PublishCommand struct {
	ActorID, OrganizationID, ID       string
	ExpectedRevision, ExpectedVersion int64
}
type ProposalView struct {
	SourceGroups                                          []string
	ID, ArticleID, AuthorID, AgentID, Title, Body, Status string
	Category                                              *string
	Tags                                                  *[]string
	BaseRevision                                          int64
	ReviewedBy, RejectionReason                           string
	ReviewedAt                                            *time.Time
}
type ProposalCommand struct {
	SourceGroups                                                 []string
	ActorID, AgentID, OrganizationID, ArticleID, ID, Title, Body string
	Category                                                     *string
	Tags                                                         *[]string
	BaseRevision                                                 int64
	Reason                                                       string
}
type Site struct {
	Title, Description, LogoAssetID, BrandColor, Theme, SEOTitle, SEODescription, ShareImageAssetID string
	Version                                                                                         int64
}
type Repository interface {
	SourceGroups(context.Context, string, string, string) ([]string, error)
	AddSources(context.Context, string, string, string, []string) error
	Load(context.Context, string, string) (domain.Article, error)
	Inspect(context.Context, string, string) (domain.Article, error)
	Insert(context.Context, domain.Article) error
	Save(context.Context, domain.Article, int64, bool) error
	Delete(context.Context, string, string, int64) error
	List(context.Context, ArticleQuery) ([]ArticleView, error)
	Revisions(context.Context, ArticleQuery) ([]ArticleView, error)
	Revision(context.Context, string, string, int64) (ArticleView, error)
	InsertProposal(context.Context, ProposalView) error
	Proposal(context.Context, string, string) (ProposalView, error)
	Proposals(context.Context, ArticleQuery) ([]ProposalView, error)
	ResolveProposal(context.Context, ProposalView) error
	SaveSite(context.Context, Site) error
	Site(context.Context) (Site, error)
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Transaction struct {
	Sources     collaboration.SourceAccess
	Media       media.References
	Audit       AuditWriter
	Articles    Repository
	Memberships organization.MembershipReader
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type PublicReader interface {
	Published(context.Context, string, int, int) ([]ArticleView, error)
	PublishedBySlug(context.Context, string) (ArticleView, error)
	Site(context.Context) (Site, error)
}
