package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strconv"
	"strings"
	"time"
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
	return ArticleView{ID: string(s.ID), OrganizationID: string(s.OrganizationID), OwnerID: string(s.OwnerID), EditorID: string(s.EditorID), EditorAgentID: string(s.EditorAgentID), Title: s.Title, Slug: s.Slug, Body: s.Body, Category: s.Category, Tags: s.Tags, Visibility: s.Visibility, Revision: s.Revision, PublishedRevision: s.PublishedRevision, Version: s.Version}
}
func membership(ctx context.Context, tx Transaction, org, actor string) (string, error) {
	if !domain.ValidArticleID(org) || !domain.ValidArticleID(actor) {
		return "", ErrInvalid
	}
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
	if err = checkSources(ctx, tx, org, actor, id, "draft"); err != nil {
		return domain.Article{}, err
	}
	return a, nil
}

// Create records the first immutable revision together with its article.
// Create 将首个不可变版本与文章一同保存。
func (s *Service) Create(ctx context.Context, in ArticleCommand) (ArticleView, error) {
	var sources []string
	id, err := cryptoutil.NewID()
	if err != nil {
		return ArticleView{}, err
	}
	if in.Visibility == "" {
		in.Visibility = "organization"
	}
	a, err := domain.NewArticle(domain.ArticleState{ID: domain.ArticleID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), OwnerID: domain.PrincipalID(in.ActorID), EditorID: domain.PrincipalID(in.ActorID), EditorAgentID: domain.PrincipalID(in.AgentID), Title: strings.TrimSpace(in.Title), Slug: in.Slug, Body: in.Body, Category: in.Category, Tags: in.Tags, Visibility: in.Visibility})
	if err != nil {
		return ArticleView{}, err
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, err := membership(ctx, tx, in.OrganizationID, in.ActorID); err != nil {
			return err
		}
		if err := tx.Articles.Insert(ctx, a); err != nil {
			return err
		}
		if err := addSources(ctx, tx, in.OrganizationID, in.ActorID, id, "draft", in.SourceGroups); err != nil {
			return err
		}
		if err := articleReferences(ctx, tx, in.ActorID, a, "revision:1", false); err != nil {
			return err
		}
		var e error
		sources, e = tx.Articles.SourceGroups(ctx, in.OrganizationID, id, "draft")
		if e != nil {
			return e
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.created", id})
	})
	if err != nil {
		return ArticleView{}, err
	}
	out := view(a)
	out.SourceGroups = sources
	return out, nil
}

// Get returns the current draft only after membership and resource checks.
// Get 在成员及资源权限检查后返回当前草稿。
func (s *Service) Get(ctx context.Context, in ArticleQuery) (ArticleView, error) {
	var out ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read")
		if err == nil {
			out = view(a)
			out.SourceGroups, err = tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ID, "draft")
		}
		return err
	})
	if err != nil {
		return ArticleView{}, err
	}
	return out, nil
}

// List applies resource visibility before bounded pagination.
// List 在有界分页前应用资源可见性。
func (s *Service) List(ctx context.Context, in ArticleQuery) ([]ArticleView, error) {
	if in.Offset < 0 || len(in.Search) > 200 || len(in.Category) > 100 || len(in.Tag) > 100 || (in.Status != "" && in.Status != "published" && in.Status != "draft") {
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
		in.ReadableGroups, err = readableGroups(ctx, tx, in.OrganizationID, in.ActorID)
		if err != nil {
			return err
		}
		out, err = tx.Articles.List(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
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
		if err = a.Revise(domain.PrincipalID(in.ActorID), domain.PrincipalID(in.AgentID), in.ExpectedRevision, in.Title, in.Slug, in.Body, in.Category, in.Tags, in.Visibility); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old, true); err != nil {
			return err
		}
		if err = addSources(ctx, tx, in.OrganizationID, in.ActorID, in.ID, "draft", in.SourceGroups); err != nil {
			return err
		}
		if err = articleReferences(ctx, tx, in.ActorID, a, "revision:"+strconv.FormatInt(a.Snapshot().Revision, 10), false); err != nil {
			return err
		}
		if err = tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.revised", in.ID}); err != nil {
			return err
		}
		out = view(a)
		out.SourceGroups, err = tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ID, "draft")
		return err
	})
	if err != nil {
		return ArticleView{}, err
	}
	return out, nil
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
		if err = articleReferences(ctx, tx, in.ActorID, a, "published", true); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old, false); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.published", in.ID})
	})
}

// Unpublish removes public access while retaining drafts and history.
// Unpublish 撤回公开访问并保留草稿与历史。
func (s *Service) Unpublish(ctx context.Context, in PublishCommand) error {
	if in.ExpectedVersion < 1 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "publish")
		if err != nil {
			return err
		}
		old := a.Snapshot().Version
		if err = a.Unpublish(in.ExpectedVersion); err != nil {
			return err
		}
		if err = tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: in.OrganizationID, ActorID: in.ActorID, Kind: "article", ConsumerID: in.ID, Slot: "published"}); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old, false); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.unpublished", in.ID})
	})
}

// Revisions returns one bounded page of authorized immutable snapshots.
// Revisions 返回一页有界的已授权不可变快照。
func (s *Service) Revisions(ctx context.Context, in ArticleQuery) ([]ArticleView, error) {
	var validationErr error
	in, validationErr = pageQuery(in)
	if validationErr != nil {
		return nil, validationErr
	}
	var out []ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		if _, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read"); err != nil {
			return err
		}
		var err error
		out, err = tx.Articles.Revisions(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Propose stores a validated candidate without modifying the draft.
// Propose 保存经过校验的候选修改，不改变草稿。
func (s *Service) Propose(ctx context.Context, in ProposalCommand) (ProposalView, error) {
	id, err := cryptoutil.NewID()
	if err != nil {
		return ProposalView{}, err
	}
	p := ProposalView{ID: id, ArticleID: in.ArticleID, AuthorID: in.ActorID, AgentID: in.AgentID, Title: in.Title, Body: in.Body, BaseRevision: in.BaseRevision, Status: "pending"}
	err = s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ArticleID, in.ActorID, "propose")
		if err != nil {
			return err
		}
		state := a.Snapshot()
		if in.AgentID != "" && !domain.ValidArticleID(in.AgentID) {
			return ErrInvalid
		}
		if err = domain.ValidateProposal(in.Title, in.Body, in.BaseRevision, state.Revision); err != nil {
			return err
		}
		category, tags := state.Category, append([]string{}, state.Tags...)
		if in.Category != nil {
			category = *in.Category
		}
		if in.Tags != nil {
			tags = append([]string{}, (*in.Tags)...)
		}
		if err = domain.ValidateProposalMetadata(category, tags); err != nil {
			return err
		}
		p.Category, p.Tags = &category, &tags
		p.SourceGroups, err = inheritedSources(ctx, tx, in.OrganizationID, in.ActorID, in.ArticleID, p.Body, in.SourceGroups)
		if err != nil {
			return err
		}
		if err = tx.Articles.InsertProposal(ctx, p); err != nil {
			return err
		}
		if err = addSources(ctx, tx, in.OrganizationID, in.ActorID, in.ArticleID, "proposal:"+p.ID, p.SourceGroups); err != nil {
			return err
		}
		if err = tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: in.OrganizationID, ActorID: in.ActorID, Kind: "article", ConsumerID: in.ArticleID, Slot: "proposal:" + p.ID, AssetIDs: media.IDs(p.Body)}); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.proposed", p.ID})
	})
	if err != nil {
		return ProposalView{}, err
	}
	return p, nil
}

// Proposals returns authorized review candidates for an article.
// Proposals 返回文章经过授权的候选提案。
func (s *Service) Proposals(ctx context.Context, in ArticleQuery) ([]ProposalView, error) {
	var validationErr error
	in, validationErr = pageQuery(in)
	if validationErr != nil {
		return nil, validationErr
	}
	var out []ProposalView
	err := s.work.Within(ctx, func(tx Transaction) error {
		if _, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read"); err != nil {
			return err
		}
		var err error
		in.ReadableGroups, err = readableGroups(ctx, tx, in.OrganizationID, in.ActorID)
		if err != nil {
			return err
		}
		out, err = tx.Articles.Proposals(ctx, in)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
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
		if !domain.ValidArticleID(in.ID) {
			return ErrInvalid
		}
		p, err := tx.Articles.Proposal(ctx, in.ArticleID, in.ID)
		if err != nil {
			return err
		}
		p.SourceGroups, err = tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ArticleID, "proposal:"+p.ID)
		if err != nil {
			return err
		}
		if err = requireGroups(ctx, tx, in.OrganizationID, in.ActorID, p.SourceGroups); err != nil {
			return ErrNotFound
		}
		state := a.Snapshot()
		if err = domain.ReviewProposal(p.Status, p.BaseRevision, state.Revision); err != nil {
			return err
		}
		category, tags := state.Category, state.Tags
		if p.Category != nil {
			category = *p.Category
		}
		if p.Tags != nil {
			tags = *p.Tags
		}
		if err = a.Revise(domain.PrincipalID(p.AuthorID), domain.PrincipalID(p.AgentID), p.BaseRevision, p.Title, state.Slug, p.Body, category, tags, state.Visibility); err != nil {
			return err
		}
		if err = addSources(ctx, tx, in.OrganizationID, in.ActorID, in.ArticleID, "draft", p.SourceGroups); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, state.Version, true); err != nil {
			return err
		}
		if err = articleReferences(ctx, tx, in.ActorID, a, "revision:"+strconv.FormatInt(a.Snapshot().Revision, 10), false); err != nil {
			return err
		}
		now := time.Now().UTC()
		p.Status = "accepted"
		p.ReviewedBy = in.ActorID
		p.ReviewedAt = &now
		if err = tx.Articles.ResolveProposal(ctx, p); err != nil {
			return err
		}
		if err := tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.proposal.accepted", in.ID}); err != nil {
			return err
		}
		out = view(a)
		out.SourceGroups, err = tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ArticleID, "draft")
		return err
	})
	if err != nil {
		return ArticleView{}, err
	}
	return out, nil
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
		if in.ExpectedVersion < 1 {
			return ErrInvalid
		}
		if in.ExpectedVersion != a.Snapshot().Version {
			return ErrConflict
		}
		if err = tx.Articles.Delete(ctx, in.OrganizationID, in.ID, in.ExpectedVersion); err != nil {
			return err
		}
		if err = tx.Media.Remove(ctx, in.OrganizationID, "article", in.ID); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.deleted", in.ID})
	})
}

// SaveSite permits only the active organization owner to update settings.
// SaveSite 只允许活跃的组织所有者更新设置。
func (s *Service) SaveSite(ctx context.Context, actor, org string, in Site) error {
	if err := domain.ValidateSite(in.Title, in.Description); err != nil {
		return err
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		role, err := membership(ctx, tx, org, actor)
		if err != nil {
			return err
		}
		if role != "owner" {
			return ErrForbidden
		}
		if in.BrandColor == "" {
			in.BrandColor = "#2563eb"
		}
		if in.Theme == "" {
			in.Theme = "system"
		}
		if err = domain.ValidateAppearance(in.LogoAssetID, in.BrandColor, in.Theme, in.SEOTitle, in.SEODescription, in.ShareImageAssetID); err != nil {
			return err
		}
		current, err := tx.Articles.Site(ctx)
		if err != nil {
			return err
		}
		if in.Version < 1 || in.Version != current.Version {
			return ErrConflict
		}
		ids := []string{}
		if in.LogoAssetID != "" {
			ids = append(ids, in.LogoAssetID)
		}
		if in.ShareImageAssetID != "" {
			ids = append(ids, in.ShareImageAssetID)
		}
		if err = tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: org, ActorID: actor, Kind: "site", ConsumerID: "1", Slot: "appearance", AssetIDs: ids, Public: true, RequireImage: true}); err != nil {
			return err
		}
		if err = tx.Articles.SaveSite(ctx, in); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{org, actor, "content.site.updated", "1"})
	})
}

func articleReferences(ctx context.Context, tx Transaction, actor string, a domain.Article, slot string, public bool) error {
	state := a.Snapshot()
	org, id := string(state.OrganizationID), string(state.ID)
	groups, e := inheritedSources(ctx, tx, org, actor, id, state.Body, nil)
	if e != nil {
		return e
	}
	if public && len(groups) > 0 {
		return ErrForbidden
	}
	if !public {
		if e = addSources(ctx, tx, org, actor, id, "draft", groups); e != nil {
			return e
		}
	}
	if e = addSources(ctx, tx, org, actor, id, slot, groups); e != nil {
		return e
	}
	return tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: org, ActorID: actor, Kind: "article", ConsumerID: id, Slot: slot, AssetIDs: media.IDs(state.Body), Public: public})
}

func pageQuery(in ArticleQuery) (ArticleQuery, error) {
	if in.Limit == 0 {
		in.Limit = 50
	}
	if in.Offset < 0 || in.Limit < 1 || in.Limit > 100 {
		return in, ErrInvalid
	}
	return in, nil
}

// RejectProposal commits a pending decision and its audit without changing draft or published revisions.
// RejectProposal 提交待审核提案的驳回决定及审计，不改变草稿或发布版本。
func (s *Service) RejectProposal(ctx context.Context, in ProposalCommand) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ArticleID, in.ActorID, "edit"); err != nil {
			return err
		}
		if !domain.ValidArticleID(in.ID) {
			return ErrInvalid
		}
		p, err := tx.Articles.Proposal(ctx, in.ArticleID, in.ID)
		if err != nil {
			return err
		}
		if err = checkSources(ctx, tx, in.OrganizationID, in.ActorID, in.ArticleID, "proposal:"+p.ID); err != nil {
			return err
		}
		if err := domain.RejectProposal(p.Status, in.Reason); err != nil {
			return err
		}
		now := time.Now().UTC()
		p.Status = "rejected"
		p.ReviewedBy = in.ActorID
		p.ReviewedAt = &now
		p.RejectionReason = strings.TrimSpace(in.Reason)
		if err := tx.Articles.ResolveProposal(ctx, p); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.proposal.rejected", in.ID})
	})
}
