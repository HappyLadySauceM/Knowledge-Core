package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
)

func (s *Store) Revision(ctx context.Context, org, id string, revision int64) (application.ArticleView, error) {
	var r revisionRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND article_id = ? AND revision = ?", org, id, revision).Take(&r).Error; e != nil {
		return application.ArticleView{}, translate(e)
	}
	return revisionView(r)
}
