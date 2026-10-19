package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"gorm.io/gorm/clause"
	"time"
)

type feedbackRow struct {
	OrganizationID, ID, EntryID, ActorID, Reason, CandidateID string
	Revision, CreatedAt                                       int64
	Helpful                                                   bool
}

func (feedbackRow) TableName() string { return "knowledge_feedback" }
func feedback(row feedbackRow) (domain.Feedback, error) {
	return domain.NewFeedback(domain.FeedbackState{ID: row.ID, OrganizationID: row.OrganizationID, EntryID: row.EntryID, ActorID: row.ActorID, Reason: row.Reason, CandidateID: row.CandidateID, Revision: row.Revision, Helpful: row.Helpful, CreatedAt: time.UnixMicro(row.CreatedAt)})
}
func (s *Store) Feedback(ctx context.Context, org, id string, revision int64, actor string, helpful bool) (domain.Feedback, error) {
	var row feedbackRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND entry_id = ? AND revision = ? AND actor_id = ? AND helpful = ?", org, id, revision, actor, helpful).Take(&row).Error; e != nil {
		return domain.Feedback{}, found(e)
	}
	return feedback(row)
}
func (s *Store) InsertFeedback(ctx context.Context, f domain.Feedback) error {
	v := f.Snapshot()
	row := feedbackRow{OrganizationID: v.OrganizationID, ID: v.ID, EntryID: v.EntryID, ActorID: v.ActorID, Reason: v.Reason, CandidateID: v.CandidateID, Revision: v.Revision, CreatedAt: v.CreatedAt.UnixMicro(), Helpful: v.Helpful}
	return saved(s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
}
func (s *Store) Feedbacks(ctx context.Context, q application.Query) ([]domain.Feedback, error) {
	var rows []feedbackRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND entry_id = ?", q.OrganizationID, q.ID).Order("created_at DESC, id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.Feedback{}
	for _, r := range rows {
		v, e := feedback(r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Helpful(ctx context.Context, org, id string) (int64, error) {
	var count int64
	e := s.db.WithContext(ctx).Model(&feedbackRow{}).Where("organization_id = ? AND entry_id = ? AND helpful = ?", org, id, true).Count(&count).Error
	return count, e
}
