// Package infrastructure persists blog articles and immutable revisions.
// Package infrastructure 持久化博客文章与不可变版本。
package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type Store struct {
	db     *gorm.DB
	public publicCache
}

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type articleRow struct {
	BodyLength     int `gorm:"->;-:migration"`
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

	ID                                                                               string `gorm:"primaryKey"`
	OrganizationID, OwnerID, EditorID, Title, Slug, Body, Category, Tags, Visibility string
	Revision, PublishedRevision, Version                                             int64
	PublicSlug                                                                       *string
	CreatedAt, UpdatedAt                                                             time.Time
}

func (articleRow) TableName() string { return "content_articles" }

type revisionRow struct {
	BodyLength     int `gorm:"->;-:migration"`
	SEOTitle       string
	SEODescription string
	NoIndex        bool

	Cover, Summary string
	Properties     string
	CoverPosition  string
	Featured       int
	Closed         bool
	PublishedAt    *time.Time `gorm:"->"`

	ArticleID                                                                        string `gorm:"primaryKey"`
	Revision                                                                         int64  `gorm:"primaryKey"`
	OrganizationID, OwnerID, EditorID, Title, Slug, Body, Category, Tags, Visibility string
	CreatedAt                                                                        time.Time
}

func (revisionRow) TableName() string { return "content_revisions" }

type siteRow struct {
	Discovery          *application.Discovery    `gorm:"serializer:json"`
	FoundedOn          string                    `json:"founded_on"`
	HomeAnimations     *bool                     `json:"home_animations"`
	RegistrationClosed bool                      `json:"registration_closed"`
	IcpNumber          string                    `json:"icp_number"`
	PoliceNumber       string                    `json:"police_number"`
	Copyright          string                    `json:"copyright"`
	Sidebar            []application.SidebarItem `gorm:"serializer:json"`
	Navigation         []application.FooterLink  `gorm:"serializer:json"`
	BottomLinks        []application.FooterLink  `gorm:"serializer:json"`
	SocialLinks        []application.SocialLink  `gorm:"serializer:json"`
	FooterLinks        []application.FooterLink  `gorm:"serializer:json"`
	Avatar             string                    `json:"avatar"`
	Nickname           string                    `json:"nickname"`
	Bio                string                    `json:"bio"`
	Slogan             string                    `json:"slogan"`
	Subtitle           string                    `json:"subtitle"`
	Announcement       string                    `json:"announcement"`
	Github             string                    `json:"github"`
	Website            string                    `json:"website"`

	Closed bool
	Icon   string

	ID                                                                                              int `gorm:"primaryKey"`
	Title, Description, LogoAssetID, BrandColor, Theme, SEOTitle, SEODescription, ShareImageAssetID string
	Version                                                                                         int64
}

func (siteRow) TableName() string { return "content_site" }
func translate(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return application.ErrNotFound
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return application.ErrConflict
	}
	return err
}
func restore(r articleRow) (domain.Article, error) {
	var tags []string
	if err := json.Unmarshal([]byte(r.Tags), &tags); err != nil {
		return domain.Article{}, err
	}
	return domain.RestoreArticle(domain.ArticleState{Autosave: r.Autosave, Cover: r.Cover, Summary: r.Summary, Properties: r.Properties, SEOTitle: r.SEOTitle, SEODescription: r.SEODescription, NoIndex: r.NoIndex, CoverPosition: r.CoverPosition, Featured: r.Featured, Closed: r.Closed, PublishedAt: r.PublishedAt, ID: domain.ArticleID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), OwnerID: domain.PrincipalID(r.OwnerID), EditorID: domain.PrincipalID(r.EditorID), Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: tags, Visibility: r.Visibility, Revision: r.Revision, PublishedRevision: r.PublishedRevision, Version: r.Version})
}
func (s *Store) Load(ctx context.Context, org, id string) (domain.Article, error) {
	var r articleRow
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND id=?", org, id).First(&r).Error
	if err != nil {
		return domain.Article{}, translate(err)
	}
	return restore(r)
}

// Inspect reads descriptions without acquiring mutation locks across consumer references.
// Inspect 读取说明时不跨消费方获取变更锁。
func (s *Store) Inspect(ctx context.Context, org, id string) (domain.Article, error) {
	var r articleRow
	if e := s.db.WithContext(ctx).Where("organization_id=? AND id=?", org, id).First(&r).Error; e != nil {
		return domain.Article{}, translate(e)
	}
	return restore(r)
}
func row(a domain.Article) articleRow {
	v := a.Snapshot()
	tags, _ := json.Marshal(v.Tags)
	return articleRow{Autosave: v.Autosave, Cover: v.Cover, Summary: v.Summary, Properties: v.Properties, SEOTitle: v.SEOTitle, SEODescription: v.SEODescription, NoIndex: v.NoIndex, CoverPosition: v.CoverPosition, Featured: v.Featured, Closed: v.Closed, PublishedAt: v.PublishedAt, ID: string(v.ID), OrganizationID: string(v.OrganizationID), OwnerID: string(v.OwnerID), EditorID: string(v.EditorID), Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: string(tags), Visibility: v.Visibility, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}
}
func (s *Store) revision(ctx context.Context, r articleRow) error {
	return translate(s.db.WithContext(ctx).Create(&revisionRow{Cover: r.Cover, Summary: r.Summary, Properties: r.Properties, SEOTitle: r.SEOTitle, SEODescription: r.SEODescription, NoIndex: r.NoIndex, CoverPosition: r.CoverPosition, Featured: r.Featured, Closed: r.Closed, PublishedAt: r.PublishedAt, ArticleID: r.ID, OrganizationID: r.OrganizationID, OwnerID: r.OwnerID, EditorID: r.EditorID, Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: r.Tags, Visibility: r.Visibility, Revision: r.Revision, CreatedAt: time.Now().UTC()}).Error)
}
func (s *Store) Insert(ctx context.Context, a domain.Article) error {
	r := row(a)
	r.CreatedAt = time.Now().UTC()
	r.UpdatedAt = r.CreatedAt
	if err := s.db.WithContext(ctx).Create(&r).Error; err != nil {
		return translate(err)
	}
	return s.revision(ctx, r)
}
func (s *Store) Save(ctx context.Context, a domain.Article, previous domain.ArticleState) error {
	expected := previous.Version
	revision := a.Snapshot().Revision != previous.Revision
	r := row(a)
	updates := map[string]any{"autosave": r.Autosave, "cover": r.Cover, "summary": r.Summary, "properties": r.Properties, "seo_title": r.SEOTitle, "seo_description": r.SEODescription, "no_index": r.NoIndex, "cover_position": r.CoverPosition, "featured": r.Featured, "closed": r.Closed, "editor_id": r.EditorID, "title": r.Title, "slug": r.Slug, "body": r.Body, "category": r.Category, "tags": r.Tags, "visibility": r.Visibility, "revision": r.Revision, "published_revision": r.PublishedRevision, "version": r.Version, "updated_at": time.Now().UTC()}
	if !revision {
		if r.PublishedRevision == 0 {
			updates["public_slug"] = nil
		} else {
			updates["public_slug"] = r.Slug
			updates["published_at"] = gorm.Expr("COALESCE(published_at, ?)", time.Now().UTC())
		}
	}
	result := s.db.WithContext(ctx).Model(&articleRow{}).Where("organization_id=? AND id=? AND version=?", r.OrganizationID, r.ID, expected).Updates(updates)
	if result.Error != nil {
		return translate(result.Error)
	}
	if result.RowsAffected != 1 {
		return application.ErrConflict
	}
	if revision {
		if previous.Autosave {
			// Retire only the transient snapshot after the version check succeeds.
			// 版本校验成功后只清理临时快照。
			if err := s.db.WithContext(ctx).Where("organization_id=? AND article_id=? AND revision=?", r.OrganizationID, r.ID, previous.Revision).Delete(&revisionRow{}).Error; err != nil {
				return translate(err)
			}
		}
		return s.revision(ctx, r)
	}
	return nil
}
func (s *Store) Delete(ctx context.Context, org, id string, version int64) error {
	result := s.db.WithContext(ctx).Where("organization_id=? AND id=? AND version=?", org, id, version).Delete(&articleRow{})
	if result.Error != nil {
		return translate(result.Error)
	}
	if result.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}
func articleView(r articleRow) (application.ArticleView, error) {
	a, err := restore(r)
	if err != nil {
		return application.ArticleView{}, err
	}
	v := a.Snapshot()
	return application.ArticleView{Autosave: v.Autosave, Cover: v.Cover, Summary: v.Summary, Properties: v.Properties, SEOTitle: v.SEOTitle, SEODescription: v.SEODescription, NoIndex: v.NoIndex, CoverPosition: v.CoverPosition, Featured: v.Featured, Closed: v.Closed, PublishedAt: v.PublishedAt, ID: string(v.ID), OrganizationID: string(v.OrganizationID), OwnerID: string(v.OwnerID), EditorID: string(v.EditorID), Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: v.Tags, Visibility: v.Visibility, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}, nil
}
func (s *Store) articles(ctx context.Context, in application.ArticleQuery) *gorm.DB {
	q := s.db.WithContext(ctx).Where("organization_id=?", in.OrganizationID)
	if in.Role != "owner" && in.Role != "admin" {
		q = q.Where("owner_id=? OR visibility='organization'", in.ActorID)
	}
	if in.Search != "" {
		term := "%" + escapeLike(strings.ToLower(in.Search)) + "%"
		q = q.Where("LOWER(title) LIKE ? ESCAPE '!' OR LOWER(body) LIKE ? ESCAPE '!'", term, term)
	}
	if in.Category != "" {
		q = q.Where("category=?", in.Category)
	}
	if in.Tag != "" {
		tag, _ := json.Marshal(in.Tag)
		q = q.Where("tags LIKE ? ESCAPE '!'", "%"+escapeLike(string(tag))+"%")
	}
	if in.Status == "changed" {
		q = q.Where("published_revision>0 AND revision>published_revision")
	} else if in.Status == "published" {
		q = q.Where("published_revision>0")
	} else if in.Status == "draft" {
		q = q.Where("published_revision=0")
	}
	return s.sourceFilter(q, in.OrganizationID, false, in.ReadableGroups)
}
func (s *Store) CountArticles(ctx context.Context, in application.ArticleQuery) (int64, error) {
	var n int64
	err := s.articles(ctx, in).Model(&articleRow{}).Count(&n).Error
	return n, err
}
func (s *Store) List(ctx context.Context, in application.ArticleQuery) ([]application.ArticleView, error) {
	q := s.articles(ctx, in)
	if in.Compact {
		// Keep full-text filtering in WHERE without copying every matching body to the API.
		// 保留正文搜索条件，避免把列表中每篇文章的全文传到接口层。
		q = q.Select(`id, organization_id, owner_id, editor_id, title, slug, category, tags, visibility,
            revision, published_revision, version, autosave, cover, cover_position, featured,
            closed, published_at, seo_title, seo_description, no_index, length(body) AS body_length`)
	}
	switch in.Sort {
	case "title":
		q = q.Order("title,id")
	case "published":
		q = q.Order("published_at DESC NULLS LAST,id")
	case "oldest":
		q = q.Order("updated_at ASC,id")
	default:
		q = q.Order("updated_at DESC,id")
	}
	var rows []articleRow
	if err := q.Offset(in.Offset).Limit(in.Limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []application.ArticleView{}
	for _, r := range rows {
		v, err := articleView(r)
		if err != nil {
			return nil, err
		}
		v.BodyLength = r.BodyLength
		// Without readable groups, sourceFilter already excludes every restricted draft.
		// 无可读分组时，sourceFilter 已排除所有带来源限制的草稿。
		if len(in.ReadableGroups) > 0 {
			v.SourceGroups, err = s.SourceGroups(ctx, in.OrganizationID, v.ID, "draft")
			if err != nil {
				return nil, err
			}
		}
		out = append(out, v)
	}
	return out, nil
}
func revisionView(r revisionRow) (application.ArticleView, error) {
	var tags []string
	if err := json.Unmarshal([]byte(r.Tags), &tags); err != nil {
		return application.ArticleView{}, err
	}
	return application.ArticleView{Cover: r.Cover, Summary: r.Summary, Properties: r.Properties, SEOTitle: r.SEOTitle, SEODescription: r.SEODescription, NoIndex: r.NoIndex, CoverPosition: r.CoverPosition, Featured: r.Featured, Closed: r.Closed, PublishedAt: r.PublishedAt, ID: r.ArticleID, OrganizationID: r.OrganizationID, OwnerID: r.OwnerID, EditorID: r.EditorID, Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: tags, Visibility: r.Visibility, Revision: r.Revision}, nil
}
func (s *Store) Revisions(ctx context.Context, in application.ArticleQuery) ([]application.ArticleView, error) {
	var rows []revisionRow
	q := s.db.WithContext(ctx).Where("organization_id=? AND article_id=?", in.OrganizationID, in.ID)
	if in.Revision != 0 {
		q = q.Where("revision=?", in.Revision)
	}
	if err := q.Order("revision DESC").Offset(in.Offset).Limit(in.Limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []application.ArticleView{}
	for _, r := range rows {
		v, err := revisionView(r)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}
func escapeLike(value string) string {
	return strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(value)
}
func (s *Store) Published(ctx context.Context, search string, offset, limit int) ([]application.ArticleView, error) {
	return s.Browse(ctx, application.ArticleQuery{Search: search, Offset: offset, Limit: limit}, false, "")
}
func (s *Store) browse(ctx context.Context, in application.ArticleQuery, featured bool, exclude string) ([]application.ArticleView, error) {
	search, offset, limit := in.Search, in.Offset, in.Limit
	var rows []revisionRow
	q := s.db.WithContext(ctx).Table("content_revisions AS r").Joins("JOIN content_articles AS a ON a.id=r.article_id AND a.published_revision=r.revision")
	if in.Category != "" {
		q = q.Where("r.category=?", in.Category)
	}
	if in.Tag != "" {
		t, _ := json.Marshal(in.Tag)
		q = q.Where("r.tags LIKE ? ESCAPE '!'", "%"+escapeLike(string(t))+"%")
	}
	if featured {
		q = q.Where("r.featured>0").Order("r.featured ASC")
	}
	if exclude != "" {
		q = q.Where("r.slug<>?", exclude)
	}
	if search != "" {
		term := "%" + escapeLike(strings.ToLower(search)) + "%"
		q = q.Where(`LOWER(r.title) LIKE ? ESCAPE '!' OR LOWER(r.body) LIKE ? ESCAPE '!' OR LOWER(r.category) LIKE ? ESCAPE '!' OR LOWER(r.tags) LIKE ? ESCAPE '!' OR LOWER(r.summary) LIKE ? ESCAPE '!'
 OR EXISTS (SELECT 1 FROM content_terms t WHERE LOWER(t.name) LIKE ? ESCAPE '!' AND
 ((t.kind='categories' AND t.slug=r.category) OR (t.kind='tags' AND r.tags LIKE ('%"' || t.slug || '"%'))))`, term, term, term, term, term, term)
	}
	q = q.Where("NOT EXISTS (SELECT 1 FROM content_provenance p WHERE p.organization_id = a.organization_id AND p.article_id = a.id AND (p.slot = 'published' OR p.slot = ('revision:' || CAST(r.revision AS TEXT))))")
	switch {
	case in.Directory:
		q = q.Select("r.article_id,r.revision,r.title,r.slug,r.category,r.tags,r.cover,r.cover_position,r.featured,r.closed,r.no_index,a.published_at,length(r.body) AS body_length")
	case in.Compact:
		q = q.Select("r.article_id,r.revision,r.title,r.slug,r.category,r.tags,r.cover,r.cover_position,r.featured,r.closed,r.no_index,a.published_at,length(r.body) AS body_length,r.summary,r.seo_title,r.seo_description,substr(r.body,1,100) AS body")
	default:
		q = q.Select("r.*,a.published_at")
	}
	if err := q.Order("a.published_at DESC,a.id").Offset(offset).Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := []application.ArticleView{}
	for _, r := range rows {
		v, err := revisionView(r)
		if err != nil {
			return nil, err
		}
		v.BodyLength = r.BodyLength
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) publishedBySlug(ctx context.Context, slug string) (application.ArticleView, error) {
	var r revisionRow
	result := s.db.WithContext(ctx).Table("content_revisions AS r").Joins("JOIN content_articles AS a ON a.id=r.article_id AND a.published_revision=r.revision").Where("a.public_slug=?", slug).Where("NOT EXISTS (SELECT 1 FROM content_provenance p WHERE p.organization_id = a.organization_id AND p.article_id = a.id AND (p.slot = 'published' OR p.slot = ('revision:' || CAST(r.revision AS TEXT))))").Select("r.*,a.published_at").Take(&r)
	if result.Error != nil {
		return application.ArticleView{}, translate(result.Error)
	}
	return revisionView(r)
}
func (s *Store) Site(ctx context.Context) (application.Site, error) {
	var r siteRow
	err := s.db.WithContext(ctx).First(&r, "id=1").Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return application.Site{HomeAnimations: new(true), Discovery: &application.Discovery{}, Title: "KnowledgeCore", BrandColor: "#425aef", Theme: "system", Version: 1}, nil
	}
	return application.Site{
		Discovery: r.Discovery, FoundedOn: r.FoundedOn,
		HomeAnimations:     r.HomeAnimations,
		RegistrationClosed: r.RegistrationClosed,
		IcpNumber:          r.IcpNumber,
		PoliceNumber:       r.PoliceNumber,
		Copyright:          r.Copyright,
		Sidebar:            r.Sidebar, Navigation: r.Navigation, BottomLinks: r.BottomLinks,
		SocialLinks: r.SocialLinks,
		FooterLinks: r.FooterLinks,
		Avatar:      r.Avatar, Nickname: r.Nickname, Bio: r.Bio, Slogan: r.Slogan, Subtitle: r.Subtitle, Announcement: r.Announcement, Github: r.Github, Website: r.Website, Closed: r.Closed, Icon: r.Icon, Title: r.Title, Description: r.Description, LogoAssetID: r.LogoAssetID, BrandColor: r.BrandColor, Theme: r.Theme, SEOTitle: r.SEOTitle, SEODescription: r.SEODescription, ShareImageAssetID: r.ShareImageAssetID, Version: r.Version}, err
}
func (s *Store) SaveSite(ctx context.Context, in application.Site) error {
	if in.FooterLinks == nil {
		in.FooterLinks = []application.FooterLink{}
	}
	r := s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"discovery", "home_animations", "registration_closed", "founded_on", "icp_number", "police_number", "copyright", "sidebar", "navigation", "bottom_links", "footer_links", "social_links", "avatar", "nickname", "bio", "slogan", "subtitle", "announcement", "github", "website", "closed", "icon", "title", "description", "logo_asset_id", "brand_color", "theme", "seo_title", "seo_description", "share_image_asset_id", "version"}), Where: clause.Where{Exprs: []clause.Expression{clause.Eq{Column: clause.Column{Table: "content_site", Name: "version"}, Value: in.Version}}}}).Create(&siteRow{
		Discovery: in.Discovery, FoundedOn: in.FoundedOn,
		HomeAnimations:     in.HomeAnimations,
		RegistrationClosed: in.RegistrationClosed,
		IcpNumber:          in.IcpNumber,
		PoliceNumber:       in.PoliceNumber,
		Copyright:          in.Copyright,
		Sidebar:            in.Sidebar, Navigation: in.Navigation, BottomLinks: in.BottomLinks,
		SocialLinks: in.SocialLinks,
		FooterLinks: in.FooterLinks,
		Avatar:      in.Avatar, Nickname: in.Nickname, Bio: in.Bio, Slogan: in.Slogan, Subtitle: in.Subtitle, Announcement: in.Announcement, Github: in.Github, Website: in.Website, Closed: in.Closed, Icon: in.Icon, ID: 1, Title: in.Title, Description: in.Description, LogoAssetID: in.LogoAssetID, BrandColor: in.BrandColor, Theme: in.Theme, SEOTitle: in.SEOTitle, SEODescription: in.SEODescription, ShareImageAssetID: in.ShareImageAssetID, Version: in.Version + 1})
	if r.Error != nil {
		return translate(r.Error)
	}
	if r.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}

func (s *Store) DeleteRevisions(ctx context.Context, org, id string, revisions []int64) error {
	result := s.db.WithContext(ctx).Where("organization_id=? AND article_id=? AND revision IN ?", org, id, revisions).Delete(&revisionRow{})
	if result.Error != nil {
		return translate(result.Error)
	}
	if result.RowsAffected != int64(len(revisions)) {
		return application.ErrNotFound
	}
	return nil
}

func (s *Store) Titles(ctx context.Context, org string, articles, pages []string) (application.ResourceTitles, error) {
	var rows []struct{ ID, Slug, Title string }
	titles := application.ResourceTitles{Articles: make(map[string]string), Pages: make(map[string]string)}
	if len(articles) > 0 {
		var ids, slugs []string
		for _, target := range articles {
			if domain.ValidArticleID(target) {
				ids = append(ids, target)
			} else {
				slugs = append(slugs, target)
			}
		}
		if err := s.articles(ctx, application.ArticleQuery{OrganizationID: org, Role: "owner"}).Table("content_articles").Select("id,slug,title").Where("id IN ? OR slug IN ?", ids, slugs).Scan(&rows).Error; err != nil {
			return application.ResourceTitles{}, err
		}
		for _, r := range rows {
			titles.Articles[r.ID] = r.Title
			titles.Articles[r.Slug] = r.Title
		}
	}
	if len(pages) > 0 {
		if err := s.pageQuery(ctx).Select("p.id,r.slug,r.title").Where("p.organization_id=? AND (p.id IN ? OR r.slug IN ?) AND p.revision=r.revision", org, pages, pages).Scan(&rows).Error; err != nil {
			return application.ResourceTitles{}, err
		}
		for _, r := range rows {
			titles.Pages[r.ID] = r.Title
			titles.Pages[r.Slug] = r.Title
		}
	}
	return titles, nil
}
