package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type pageRow struct {
	ID, OrganizationID, Slug             string
	PublicSlug                           *string
	Version, Revision, PublishedRevision int64
	UpdatedAt                            time.Time
}

func (pageRow) TableName() string { return "content_pages" }

type pageRevisionRow struct {
	PageID   string
	Revision int64
	application.PageInput
	CreatedAt time.Time
}

func (pageRevisionRow) TableName() string { return "content_page_revisions" }

func (s *Store) PageState(ctx context.Context, org, id string, lock bool) (domain.PageState, error) {
	var r pageRow
	db := s.db.WithContext(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	e := db.Where("id=? AND organization_id=?", id, org).Take(&r).Error
	v := domain.PageState{ID: r.ID, OrganizationID: r.OrganizationID, Slug: r.Slug, Revision: r.Revision, PublishedRevision: r.PublishedRevision, Version: r.Version}
	if r.PublicSlug != nil {
		v.PublicSlug = *r.PublicSlug
	}
	return v, translate(e)
}

func (s *Store) pageQuery(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Table("content_pages AS p").Joins("JOIN content_page_revisions AS r ON r.page_id=p.id")
}

const pageSummary = "p.id,r.revision,r.title,r.slug,r.format,r.layout,r.seo_description,r.no_index,r.created_at"

func (s *Store) PageVersion(ctx context.Context, id string, revision int64) (application.PageView, error) {
	var v application.PageView
	err := s.pageQuery(ctx).Select("p.id,p.version,p.published_revision,r.*").Where("p.id=? AND r.revision=?", id, revision).Take(&v).Error
	return v, translate(err)
}
func (s *Store) PageList(ctx context.Context, org, id string) ([]application.PageView, error) {
	rows := []application.PageView{}
	q := s.pageQuery(ctx).Select(pageSummary+",p.version,p.published_revision").Where("p.organization_id=?", org)
	if id != "" {
		q = q.Where("p.id=?", id).Order("r.revision DESC")
	} else {
		q = q.Where("p.revision=r.revision").Order("p.updated_at DESC,p.id")
	}
	err := q.Find(&rows).Error
	return rows, err
}
func (s *Store) publicPages(ctx context.Context, slug string) ([]application.PageView, error) {
	rows := []application.PageView{}
	q := s.pageQuery(ctx).Where("p.published_revision=r.revision").Select(pageSummary).Order("r.title,p.id")
	if slug != "" {
		q = q.Where("p.public_slug=?", slug).Select("p.id,r.*")
	}
	err := q.Find(&rows).Error
	return rows, err
}
func (s *Store) SavePage(ctx context.Context, st domain.PageState, version int64, draft *application.PageInput) error {
	r := pageRow{ID: st.ID, OrganizationID: st.OrganizationID, Version: st.Version, Revision: st.Revision, PublishedRevision: st.PublishedRevision, Slug: st.Slug, UpdatedAt: time.Now().UTC()}
	if st.PublicSlug != "" {
		r.PublicSlug = &st.PublicSlug
	}
	db := s.db.WithContext(ctx)
	var res *gorm.DB
	if version == 0 {
		res = db.Create(&r)
	} else {
		res = db.Where("id=? AND organization_id=? AND version=?", st.ID, st.OrganizationID, version).Select("slug", "public_slug", "version", "revision", "published_revision", "updated_at").Updates(&r)
	}
	if res.Error != nil {
		return translate(res.Error)
	}
	if res.RowsAffected != 1 {
		return application.ErrConflict
	}
	if draft != nil {
		return translate(db.Create(&pageRevisionRow{PageID: r.ID, Revision: r.Revision, PageInput: *draft, CreatedAt: r.UpdatedAt}).Error)
	}
	return nil
}
func (s *Store) DeletePage(ctx context.Context, st domain.PageState) error {
	res := s.db.WithContext(ctx).Where("id=? AND organization_id=? AND version=?", st.ID, st.OrganizationID, st.Version).Delete(&pageRow{})
	if res.Error != nil {
		return translate(res.Error)
	}
	if res.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}
