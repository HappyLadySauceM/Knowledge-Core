package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
)

type groupReferenceRow struct {
	OrganizationID, GroupID, Kind, ResourceID string
	Revision                                  int64
}

func (groupReferenceRow) TableName() string { return "collaboration_group_references" }
func (s *Store) GroupReferences(ctx context.Context, org, id string) ([]application.Reference, error) {
	var rows []groupReferenceRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ?", org, id).Order("kind, resource_id").Find(&rows).Error
	out := make([]application.Reference, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Reference{Kind: r.Kind, ID: r.ResourceID, Revision: r.Revision})
	}
	return out, e
}
func (s *Store) ReplaceGroupReferences(ctx context.Context, org, id string, refs []application.Reference) error {
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ?", org, id).Delete(&groupReferenceRow{}).Error; e != nil {
		return e
	}
	for _, r := range refs {
		if e := s.db.WithContext(ctx).Create(&groupReferenceRow{OrganizationID: org, GroupID: id, Kind: r.Kind, ResourceID: r.ID, Revision: r.Revision}).Error; e != nil {
			return e
		}
	}
	return nil
}
