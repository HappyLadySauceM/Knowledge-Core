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

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type articleRow struct {
	ID                                                                     string `gorm:"primaryKey"`
	OrganizationID, OwnerID, Title, Slug, Body, Category, Tags, Visibility string
	Revision, PublishedRevision, Version                                   int64
	PublicSlug                                                             *string
	CreatedAt, UpdatedAt                                                   time.Time
}

func (articleRow) TableName() string { return "content_articles" }

type revisionRow struct {
	ArticleID                                                              string `gorm:"primaryKey"`
	Revision                                                               int64  `gorm:"primaryKey"`
	OrganizationID, OwnerID, Title, Slug, Body, Category, Tags, Visibility string
	CreatedAt                                                              time.Time
}

func (revisionRow) TableName() string { return "content_revisions" }

type proposalRow struct {
	ID                                       string `gorm:"primaryKey"`
	ArticleID, AuthorID, Title, Body, Status string
	BaseRevision                             int64
	ReviewedBy                               *string
	ReviewedAt                               *time.Time
	RejectionReason                          string
	CreatedAt                                time.Time
}

func (proposalRow) TableName() string { return "content_proposals" }

type siteRow struct {
	ID                 int `gorm:"primaryKey"`
	Title, Description string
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
	return domain.RestoreArticle(domain.ArticleState{ID: domain.ArticleID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), OwnerID: domain.PrincipalID(r.OwnerID), Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: tags, Visibility: r.Visibility, Revision: r.Revision, PublishedRevision: r.PublishedRevision, Version: r.Version})
}
func (s *Store) Load(ctx context.Context, org, id string) (domain.Article, error) {
	var r articleRow
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND id=?", org, id).First(&r).Error
	if err != nil {
		return domain.Article{}, translate(err)
	}
	return restore(r)
}
func row(a domain.Article) articleRow {
	v := a.Snapshot()
	tags, _ := json.Marshal(v.Tags)
	return articleRow{ID: string(v.ID), OrganizationID: string(v.OrganizationID), OwnerID: string(v.OwnerID), Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: string(tags), Visibility: v.Visibility, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}
}
func (s *Store) revision(ctx context.Context, r articleRow) error {
	return translate(s.db.WithContext(ctx).Create(&revisionRow{ArticleID: r.ID, OrganizationID: r.OrganizationID, OwnerID: r.OwnerID, Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: r.Tags, Visibility: r.Visibility, Revision: r.Revision, CreatedAt: time.Now().UTC()}).Error)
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
func (s *Store) Save(ctx context.Context, a domain.Article, expected int64, revision bool) error {
	r := row(a)
	updates := map[string]any{"title": r.Title, "slug": r.Slug, "body": r.Body, "category": r.Category, "tags": r.Tags, "visibility": r.Visibility, "revision": r.Revision, "published_revision": r.PublishedRevision, "version": r.Version, "updated_at": time.Now().UTC()}
	if !revision {
		if r.PublishedRevision == 0 {
			updates["public_slug"] = nil
		} else {
			updates["public_slug"] = r.Slug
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
	return application.ArticleView{ID: string(v.ID), OrganizationID: string(v.OrganizationID), OwnerID: string(v.OwnerID), Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: v.Tags, Visibility: v.Visibility, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}, nil
}
func (s *Store) List(ctx context.Context, in application.ArticleQuery) ([]application.ArticleView, error) {
	q := s.db.WithContext(ctx).Where("organization_id=?", in.OrganizationID)
	if in.Role != "owner" && in.Role != "admin" {
		q = q.Where("owner_id=? OR visibility='organization'", in.ActorID)
	}
	var rows []articleRow
	if err := q.Order("updated_at DESC,id").Offset(in.Offset).Limit(in.Limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := []application.ArticleView{}
	for _, r := range rows {
		v, err := articleView(r)
		if err != nil {
			return nil, err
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
	return application.ArticleView{ID: r.ArticleID, OrganizationID: r.OrganizationID, OwnerID: r.OwnerID, Title: r.Title, Slug: r.Slug, Body: r.Body, Category: r.Category, Tags: tags, Visibility: r.Visibility, Revision: r.Revision}, nil
}
func (s *Store) Revisions(ctx context.Context, in application.ArticleQuery) ([]application.ArticleView, error) {
	var rows []revisionRow
	if err := s.db.WithContext(ctx).Where("organization_id=? AND article_id=?", in.OrganizationID, in.ID).Order("revision DESC").Offset(in.Offset).Limit(in.Limit).Find(&rows).Error; err != nil {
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
func (s *Store) InsertProposal(ctx context.Context, p application.ProposalView) error {
	return translate(s.db.WithContext(ctx).Create(&proposalRow{ID: p.ID, ArticleID: p.ArticleID, AuthorID: p.AuthorID, Title: p.Title, Body: p.Body, BaseRevision: p.BaseRevision, Status: p.Status, CreatedAt: time.Now().UTC()}).Error)
}
func proposalView(r proposalRow) application.ProposalView {
	reviewer := ""
	if r.ReviewedBy != nil {
		reviewer = *r.ReviewedBy
	}
	return application.ProposalView{ID: r.ID, ArticleID: r.ArticleID, AuthorID: r.AuthorID, Title: r.Title, Body: r.Body, BaseRevision: r.BaseRevision, Status: r.Status, ReviewedBy: reviewer, ReviewedAt: r.ReviewedAt, RejectionReason: r.RejectionReason}
}
func (s *Store) Proposal(ctx context.Context, article, id string) (application.ProposalView, error) {
	var r proposalRow
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("article_id=? AND id=?", article, id).First(&r).Error
	return proposalView(r), translate(err)
}
func (s *Store) Proposals(ctx context.Context, in application.ArticleQuery) ([]application.ProposalView, error) {
	var rows []proposalRow
	err := s.db.WithContext(ctx).Where("article_id=?", in.ID).Order("created_at DESC,id").Offset(in.Offset).Limit(in.Limit).Find(&rows).Error
	out := []application.ProposalView{}
	for _, r := range rows {
		out = append(out, proposalView(r))
	}
	return out, err
}
func (s *Store) ResolveProposal(ctx context.Context, p application.ProposalView) error {
	r := s.db.WithContext(ctx).Model(&proposalRow{}).Where("article_id=? AND id=? AND status='pending'", p.ArticleID, p.ID).Updates(map[string]any{"status": p.Status, "reviewed_by": p.ReviewedBy, "reviewed_at": p.ReviewedAt, "rejection_reason": p.RejectionReason})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}
func (s *Store) Published(ctx context.Context, search string, offset, limit int) ([]application.ArticleView, error) {
	var rows []revisionRow
	q := s.db.WithContext(ctx).Table("content_revisions AS r").Joins("JOIN content_articles AS a ON a.id=r.article_id AND a.published_revision=r.revision")
	if search != "" {
		term := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(r.title) LIKE ? OR LOWER(r.body) LIKE ? OR LOWER(r.category) LIKE ? OR LOWER(r.tags) LIKE ?", term, term, term, term)
	}
	if err := q.Select("r.*").Order("a.updated_at DESC,a.id").Offset(offset).Limit(limit).Scan(&rows).Error; err != nil {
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
func (s *Store) PublishedBySlug(ctx context.Context, slug string) (application.ArticleView, error) {
	var r revisionRow
	result := s.db.WithContext(ctx).Table("content_revisions AS r").Joins("JOIN content_articles AS a ON a.id=r.article_id AND a.published_revision=r.revision").Where("a.public_slug=?", slug).Select("r.*").Take(&r)
	if result.Error != nil {
		return application.ArticleView{}, translate(result.Error)
	}
	return revisionView(r)
}
func (s *Store) Site(ctx context.Context) (application.Site, error) {
	var r siteRow
	err := s.db.WithContext(ctx).First(&r, "id=1").Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return application.Site{Title: "Knowledge-Core"}, nil
	}
	return application.Site{Title: r.Title, Description: r.Description}, err
}
func (s *Store) SaveSite(ctx context.Context, in application.Site) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"title", "description"})}).Create(&siteRow{ID: 1, Title: in.Title, Description: in.Description}).Error
}
