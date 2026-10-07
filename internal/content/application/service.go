package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
)

type Service struct {
	work   UnitOfWork
	public PublicReader
}

// New binds an explicit transaction coordinator and the public read port.
// New 绑定显式事务协调器及公开读取端口。
func New(work UnitOfWork, public PublicReader) *Service { return &Service{work: work, public: public} }
func view(a domain.Article) ArticleView {
	s := a.Snapshot()
	return ArticleView{ID: string(s.ID), OrganizationID: string(s.OrganizationID), OwnerID: string(s.OwnerID), Title: s.Title, Slug: s.Slug, Body: s.Body, Category: s.Category, Tags: s.Tags, Visibility: s.Visibility, Revision: s.Revision, PublishedRevision: s.PublishedRevision}
}
func membership(ctx context.Context, tx Transaction, org, actor string) (string, error) {
	m, err := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: org, UserID: actor})
	return m.Role, err
}
func loadAuthorized(ctx context.Context, tx Transaction, org, id, actor, action string) (domain.Article, error) {
	if !domain.ValidArticleID(id) {
		return domain.Article{}, ErrInvalid
	}
	role, err := membership(ctx, tx, org, actor)
	if err != nil {
		return domain.Article{}, err
	}
	a, err := tx.Articles.Load(ctx, org, id)
	if err != nil {
		return a, err
	}
	if !a.CanAccess(actor, role, action) {
		return a, ErrForbidden
	}
	return a, nil
}

// Create records the first immutable revision together with its article.
// Create 将首个不可变版本与文章一同保存。
func (s *Service) Create(ctx context.Context, in ArticleCommand) (ArticleView, error) {
	id, err := cryptoutil.NewID()
	if err != nil {
		return ArticleView{}, err
	}
	if in.Visibility == "" {
		in.Visibility = "organization"
	}
	a, err := domain.NewArticle(domain.ArticleState{ID: domain.ArticleID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), OwnerID: domain.PrincipalID(in.ActorID), Title: strings.TrimSpace(in.Title), Slug: in.Slug, Body: in.Body, Category: in.Category, Tags: in.Tags, Visibility: in.Visibility})
	if err != nil {
		return ArticleView{}, err
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, err := membership(ctx, tx, in.OrganizationID, in.ActorID); err != nil {
			return err
		}
		return tx.Articles.Insert(ctx, a)
	})
	if err != nil {
		return ArticleView{}, err
	}
	return view(a), nil
}

// Get returns the current draft only after membership and resource checks.
// Get 在成员及资源权限检查后返回当前草稿。
func (s *Service) Get(ctx context.Context, in ArticleQuery) (ArticleView, error) {
	var out ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read")
		if err == nil {
			out = view(a)
		}
		return err
	})
	return out, err
}

// List applies resource visibility before bounded pagination.
// List 在有界分页前应用资源可见性。
func (s *Service) List(ctx context.Context, in ArticleQuery) ([]ArticleView, error) {
	if in.Offset < 0 {
		return nil, ErrInvalid
	}
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Limit < 1 || in.Limit > 100 {
		return nil, ErrInvalid
	}
	var out []ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		role, err := membership(ctx, tx, in.OrganizationID, in.ActorID)
		if err != nil {
			return err
		}
		in.Role = role
		out, err = tx.Articles.List(ctx, in)
		return err
	})
	return out, err
}

// Revise uses compare-and-swap; failure leaves the current and published revisions unchanged.
// Revise 使用比较并交换；失败时当前版本和发布版本均保持不变。
func (s *Service) Revise(ctx context.Context, in ArticleCommand) (ArticleView, error) {
	var out ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "edit")
		if err != nil {
			return err
		}
		old := a.Snapshot().Version
		if err = a.Revise(in.ExpectedRevision, in.Title, in.Slug, in.Body, in.Category, in.Tags, in.Visibility); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old, true); err != nil {
			return err
		}
		out = view(a)
		return nil
	})
	return out, err
}

// Publish fixes the public revision to the expected saved draft.
// Publish 将公开版本固定到指定的已保存草稿。
func (s *Service) Publish(ctx context.Context, in PublishCommand) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "publish")
		if err != nil {
			return err
		}
		old := a.Snapshot().Version
		if err = a.Publish(in.ExpectedRevision); err != nil {
			return err
		}
		return tx.Articles.Save(ctx, a, old, false)
	})
}

// Unpublish removes public access while retaining drafts and history.
// Unpublish 撤回公开访问并保留草稿与历史。
func (s *Service) Unpublish(ctx context.Context, in PublishCommand) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "publish")
		if err != nil {
			return err
		}
		old := a.Snapshot().Version
		if err = a.Unpublish(); err != nil {
			return err
		}
		return tx.Articles.Save(ctx, a, old, false)
	})
}

// Revisions returns at most one hundred authorized immutable snapshots.
// Revisions 最多返回一百个经过授权的不可变快照。
func (s *Service) Revisions(ctx context.Context, in ArticleQuery) ([]ArticleView, error) {
	var out []ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		if _, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read"); err != nil {
			return err
		}
		var err error
		out, err = tx.Articles.Revisions(ctx, in.OrganizationID, in.ID)
		return err
	})
	return out, err
}

// Propose stores a validated candidate without modifying the draft.
// Propose 保存经过校验的候选修改，不改变草稿。
func (s *Service) Propose(ctx context.Context, in ProposalCommand) (ProposalView, error) {
	id, err := cryptoutil.NewID()
	if err != nil {
		return ProposalView{}, err
	}
	p := ProposalView{ID: id, ArticleID: in.ArticleID, AuthorID: in.ActorID, Title: in.Title, Body: in.Body, BaseRevision: in.BaseRevision, Status: "pending"}
	err = s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ArticleID, in.ActorID, "propose")
		if err != nil {
			return err
		}
		state := a.Snapshot()
		if err = domain.ValidateProposal(in.Title, in.Body, in.BaseRevision, state.Revision); err != nil {
			return err
		}
		return tx.Articles.InsertProposal(ctx, p)
	})
	return p, err
}

// Proposals returns authorized review candidates for an article.
// Proposals 返回文章经过授权的候选提案。
func (s *Service) Proposals(ctx context.Context, in ArticleQuery) ([]ProposalView, error) {
	var out []ProposalView
	err := s.work.Within(ctx, func(tx Transaction) error {
		if _, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read"); err != nil {
			return err
		}
		var err error
		out, err = tx.Articles.Proposals(ctx, in.OrganizationID, in.ID)
		return err
	})
	return out, err
}

// AcceptProposal atomically applies a pending proposal and rejects stale bases.
// AcceptProposal 原子应用待处理提案，并拒绝过期基础版本。
func (s *Service) AcceptProposal(ctx context.Context, in ProposalCommand) (ArticleView, error) {
	var out ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ArticleID, in.ActorID, "edit")
		if err != nil {
			return err
		}
		p, err := tx.Articles.Proposal(ctx, in.ArticleID, in.ID)
		if err != nil {
			return err
		}
		state := a.Snapshot()
		if err = domain.ReviewProposal(p.Status, p.BaseRevision, state.Revision); err != nil {
			return err
		}
		if err = a.Revise(p.BaseRevision, p.Title, state.Slug, p.Body, state.Category, state.Tags, state.Visibility); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, state.Version, true); err != nil {
			return err
		}
		if err = tx.Articles.ResolveProposal(ctx, in.ArticleID, in.ID, "accepted"); err != nil {
			return err
		}
		out = view(a)
		return nil
	})
	return out, err
}

// Published searches bounded pages of public snapshots only.
// Published 只检索有界分页的公开快照。
func (s *Service) Published(ctx context.Context, search string, offset, limit int) ([]ArticleView, error) {
	if offset < 0 || limit < 1 || limit > 100 || len(search) > 200 {
		return nil, ErrInvalid
	}
	return s.public.Published(ctx, search, offset, limit)
}

// PublishedBySlug resolves the public permalink without exposing newer drafts.
// PublishedBySlug 解析公开链接，不暴露后续草稿。
func (s *Service) PublishedBySlug(ctx context.Context, slug string) (ArticleView, error) {
	return s.public.PublishedBySlug(ctx, slug)
}

// Site returns public display settings without member or credential data.
// Site 返回公开展示设置，不包含成员或凭据数据。
func (s *Service) Site(ctx context.Context) (Site, error) { return s.public.Site(ctx) }

// Delete removes an authorized article and its dependent history atomically.
// Delete 原子删除经过授权的文章及其从属历史。
func (s *Service) Delete(ctx context.Context, in PublishCommand) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "delete")
		if err != nil {
			return err
		}
		return tx.Articles.Delete(ctx, in.OrganizationID, in.ID, a.Snapshot().Version)
	})
}

// SaveSite permits only the active organization owner to update settings.
// SaveSite 只允许活跃的组织所有者更新设置。
func (s *Service) SaveSite(ctx context.Context, actor, org string, in Site) error {
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 200 || len(in.Description) > 2000 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		role, err := membership(ctx, tx, org, actor)
		if err != nil {
			return err
		}
		if role != "owner" {
			return ErrForbidden
		}
		return tx.Articles.SaveSite(ctx, in)
	})
}
