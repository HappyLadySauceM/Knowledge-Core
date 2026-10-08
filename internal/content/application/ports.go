// Package application coordinates authorized blog use cases.
// Package application 编排经过授权的博客用例。
package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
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
	ID, OrganizationID, OwnerID, Title, Slug, Body, Category, Visibility string
	Tags                                                                 []string
	Revision, PublishedRevision, Version                                 int64
}
type ArticleCommand struct {
	ActorID, OrganizationID, ID, Title, Slug, Body, Category, Visibility string
	Tags                                                                 []string
	ExpectedRevision                                                     int64
}
type ArticleQuery struct {
	ActorID, OrganizationID, ID, Role string
	Offset, Limit                     int
}
type PublishCommand struct {
	ActorID, OrganizationID, ID       string
	ExpectedRevision, ExpectedVersion int64
}
type ProposalView struct {
	ID, ArticleID, AuthorID, Title, Body, Status string
	BaseRevision                                 int64
	ReviewedBy, RejectionReason                  string
	ReviewedAt                                   *time.Time
}
type ProposalCommand struct {
	ActorID, OrganizationID, ArticleID, ID, Title, Body string
	BaseRevision                                        int64
	Reason                                              string
}
type Site struct{ Title, Description string }
type Repository interface {
	Load(context.Context, string, string) (domain.Article, error)
	Insert(context.Context, domain.Article) error
	Save(context.Context, domain.Article, int64, bool) error
	Delete(context.Context, string, string, int64) error
	List(context.Context, ArticleQuery) ([]ArticleView, error)
	Revisions(context.Context, ArticleQuery) ([]ArticleView, error)
	InsertProposal(context.Context, ProposalView) error
	Proposal(context.Context, string, string) (ProposalView, error)
	Proposals(context.Context, ArticleQuery) ([]ProposalView, error)
	ResolveProposal(context.Context, ProposalView) error
	SaveSite(context.Context, Site) error
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Transaction struct {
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
