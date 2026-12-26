package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strconv"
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
	return ArticleView{Autosave: s.Autosave, Cover: s.Cover, Summary: s.Summary, Properties: s.Properties, SEOTitle: s.SEOTitle, SEODescription: s.SEODescription, NoIndex: s.NoIndex, CoverPosition: s.CoverPosition, Featured: s.Featured, Closed: s.Closed, PublishedAt: s.PublishedAt, ID: string(s.ID), OrganizationID: string(s.OrganizationID), OwnerID: string(s.OwnerID), EditorID: string(s.EditorID), Title: s.Title, Slug: s.Slug, Body: s.Body, Category: s.Category, Tags: s.Tags, Visibility: s.Visibility, Revision: s.Revision, PublishedRevision: s.PublishedRevision, Version: s.Version}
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

// Create records the first revision together with its article.
// Create 将首个版本与文章一同保存。
func (s *Service) Create(ctx context.Context, in ArticleCommand) (ArticleView, error) {
	var sources []string
	id, err := cryptoutil.NewID()
	if err != nil {
		return ArticleView{}, err
	}
	if in.Visibility == "" {
		in.Visibility = "organization"
	}
	a, err := domain.NewArticle(domain.ArticleState{Autosave: in.Autosave, ID: domain.ArticleID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), OwnerID: domain.PrincipalID(in.ActorID), EditorID: domain.PrincipalID(in.ActorID), Title: strings.TrimSpace(in.Title), Slug: in.Slug, Body: in.Body, Category: in.Category, Tags: in.Tags, Visibility: in.Visibility})
	if err != nil {
		return ArticleView{}, err
	}
	if err = a.SetSearch(in.SEOTitle, in.SEODescription, in.NoIndex); err != nil {
		return ArticleView{}, err
	}
	if err = a.SetProperties(in.Properties); err != nil {
		return ArticleView{}, err
	}
	if err = a.Presentation(in.Cover, in.CoverPosition, in.Summary, in.Featured, in.Closed); err != nil {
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
		old := a.Snapshot()
		if err = a.Revise(domain.PrincipalID(in.ActorID), in.ExpectedRevision, in.Title, in.Slug, in.Body, in.Category, in.Tags, in.Visibility, in.Autosave); err != nil {
			return err
		}
		if err = a.SetSearch(in.SEOTitle, in.SEODescription, in.NoIndex); err != nil {
			return err
		}
		if err = a.SetProperties(in.Properties); err != nil {
			return err
		}
		if err = a.Presentation(in.Cover, in.CoverPosition, in.Summary, in.Featured, in.Closed); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old); err != nil {
			return err
		}
		if old.Autosave {
			if err = clearRevisionMedia(ctx, tx, in.OrganizationID, in.ActorID, in.ID, old.Revision); err != nil {
				return err
			}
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
		old := a.Snapshot()
		if in.ExpectedVersion != 0 && in.ExpectedVersion != old.Version {
			return ErrConflict
		}
		if err = a.Publish(in.ExpectedRevision); err != nil {
			return err
		}
		if err = articleReferences(ctx, tx, in.ActorID, a, "published", true); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old); err != nil {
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
		old := a.Snapshot()
		if err = tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: in.OrganizationID, ActorID: in.ActorID, Kind: "article", ConsumerID: in.ID, Slot: "published:cover"}); err != nil {
			return err
		}
		if err = a.Unpublish(in.ExpectedVersion); err != nil {
			return err
		}
		if err = tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: in.OrganizationID, ActorID: in.ActorID, Kind: "article", ConsumerID: in.ID, Slot: "published"}); err != nil {
			return err
		}
		if err = tx.Articles.Save(ctx, a, old); err != nil {
			return err
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.unpublished", in.ID})
	})
}

// Revisions returns one bounded page of authorized snapshots.
// Revisions 返回一页有界的已授权快照。
func (s *Service) Revisions(ctx context.Context, in ArticleQuery) ([]ArticleView, error) {
	var validationErr error
	in, validationErr = pageQuery(in)
	if validationErr != nil {
		return nil, validationErr
	}
	var out []ArticleView
	err := s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "read")
		if err != nil {
			return err
		}
		out, err = tx.Articles.Revisions(ctx, in)
		state := a.Snapshot()
		for i := range out {
			out[i].Autosave = state.Autosave && state.Revision == out[i].Revision
		}
		return err
	})
	if err != nil {
		return nil, err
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
	if len(in.SocialLinks) > 24 {
		return ErrInvalid
	}
	for _, link := range in.SocialLinks {
		if !domain.ValidSocial(link.Platform, link.Label, link.URL) {
			return ErrInvalid
		}
	}
	if len(in.FooterLinks) > 41 || !domain.ValidSitePages(in.FoundedOn, in.IcpNumber, in.PoliceNumber, in.Copyright, "", "") {
		return ErrInvalid
	}
	if err := in.validateLinks(); err != nil {
		return err
	}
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
		if in.HomeAnimations == nil {
			in.HomeAnimations = current.HomeAnimations
		}
		if in.Sidebar == nil {
			in.Sidebar = current.Sidebar
		}
		if in.Discovery == nil {
			in.Discovery = current.Discovery
		}
		if in.Discovery == nil {
			in.Discovery = &Discovery{}
		}
		if !in.Discovery.valid() {
			return ErrInvalid
		}
		for _, id := range in.bindings() {
			st, e := tx.Articles.PageState(ctx, org, id, true)
			if e != nil {
				return e
			}
			if st.PublishedRevision == 0 && !current.bound(id) {
				return ErrInvalid
			}
		}
		if in.Version < 1 || in.Version != current.Version {
			return ErrConflict
		}
		if err := domain.ValidateProfile(in.Avatar, in.Nickname, in.Bio, in.Slogan, in.Subtitle, in.Announcement, in.Github, in.Website); err != nil {
			return err
		}
		ids, err := sidebarImages(in.Sidebar)
		if err != nil {
			return err
		}
		if in.Avatar != "" {
			ids = append(ids, in.Avatar)
		}
		if in.Icon != "" {
			ids = append(ids, in.Icon)
		}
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
	var covers []string
	if state.Cover != "" {
		covers = []string{state.Cover}
	}
	if err := tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: org, ActorID: actor, Kind: "article", ConsumerID: id, Slot: slot + ":cover", AssetIDs: covers, Public: public, RequireImage: true}); err != nil {
		return err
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

func clearRevisionMedia(ctx context.Context, tx Transaction, org, actor, id string, revision int64) error {
	slot := "revision:" + strconv.FormatInt(revision, 10)
	for _, key := range []string{slot, slot + ":cover"} {
		if err := tx.Media.Replace(ctx, media.ReferenceSet{OrganizationID: org, ActorID: actor, Kind: "article", ConsumerID: id, Slot: key}); err != nil {
			return err
		}
	}
	return nil
}

// DeleteRevisions checks every requested snapshot under the article lock before deleting any.
// DeleteRevisions 在文章锁内校验所有选中版本，再统一删除。
func (s *Service) DeleteRevisions(ctx context.Context, in ArticleQuery, revisions []int64) error {
	if len(revisions) == 0 || len(revisions) > 500 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		a, err := loadAuthorized(ctx, tx, in.OrganizationID, in.ID, in.ActorID, "delete")
		if err != nil {
			return err
		}
		seen := make(map[int64]bool, len(revisions))
		for _, revision := range revisions {
			if seen[revision] {
				return ErrInvalid
			}
			seen[revision] = true
			if err = a.CheckRevisionDeletion(revision); err != nil {
				return err
			}
		}
		if err = tx.Articles.DeleteRevisions(ctx, in.OrganizationID, in.ID, revisions); err != nil {
			return err
		}
		for _, revision := range revisions {
			if err = clearRevisionMedia(ctx, tx, in.OrganizationID, in.ActorID, in.ID, revision); err != nil {
				return err
			}
		}
		return tx.Audit.Record(ctx, AuditRecord{in.OrganizationID, in.ActorID, "content.revision_deleted", in.ID})
	})
}

// Titles resolves current draft titles for a bounded set of owner-visible resources.
// Titles 批量查询站主可见资源的当前草稿标题。
func (s *Service) Titles(ctx context.Context, o PageOwner, articles, pages []string) (ResourceTitles, error) {
	if len(articles)+len(pages) > 100 {
		return ResourceTitles{}, ErrInvalid
	}
	var titles ResourceTitles
	err := s.withPageOwner(ctx, o, func(tx Transaction) error {
		var e error
		titles, e = tx.Articles.Titles(ctx, o.Org, articles, pages)
		return e
	})
	return titles, err
}
