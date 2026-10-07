// Package application coordinates authorized blog use cases.
// Package application 编排经过授权的博客用例。
package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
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
	Revision, PublishedRevision                                          int64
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
	ActorID, OrganizationID, ID string
	ExpectedRevision            int64
}
type ProposalView struct {
	ID, ArticleID, AuthorID, Title, Body, Status string
	BaseRevision                                 int64
}
type ProposalCommand struct {
	ActorID, OrganizationID, ArticleID, ID, Title, Body string
	BaseRevision                                        int64
}
type Site struct{ Title, Description string }
type Repository interface {
	Load(context.Context, string, string) (domain.Article, error)
	Insert(context.Context, domain.Article) error
	Save(context.Context, domain.Article, int64, bool) error
	Delete(context.Context, string, string, int64) error
	List(context.Context, ArticleQuery) ([]ArticleView, error)
	Revisions(context.Context, string, string) ([]ArticleView, error)
	InsertProposal(context.Context, ProposalView) error
	Proposal(context.Context, string, string) (ProposalView, error)
	Proposals(context.Context, string, string) ([]ProposalView, error)
	ResolveProposal(context.Context, string, string, string) error
	SaveSite(context.Context, Site) error
}
type Transaction struct {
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
	SaveSite(context.Context, Site) error
}
