package infrastructure

import (
	"context"
	"gorm.io/gorm/clause"
)

type replyLinkRow struct{ OrganizationID, GroupID, MessageID, AgentID, RunID string }

func (replyLinkRow) TableName() string { return "collaboration_reply_links" }
func (s *Store) LinkReply(ctx context.Context, org, group, message, agent, run string) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "organization_id"}, {Name: "message_id"}, {Name: "agent_id"}}, DoUpdates: clause.AssignmentColumns([]string{"run_id"})}).Create(&replyLinkRow{OrganizationID: org, GroupID: group, MessageID: message, AgentID: agent, RunID: run}).Error
}
func (s *Store) ReplyRuns(ctx context.Context, org, group, message string) ([]string, error) {
	var ids []string
	e := s.db.WithContext(ctx).Model(&replyLinkRow{}).Where("organization_id = ? AND group_id = ? AND message_id = ?", org, group, message).Order("agent_id").Limit(20).Pluck("run_id", &ids).Error
	return ids, e
}
