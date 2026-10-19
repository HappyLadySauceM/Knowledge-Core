package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type accessRow struct {
	OrganizationID string `gorm:"primaryKey"`
}

func (accessRow) TableName() string { return "collaboration_access" }

type groupRow struct {
	ID, OrganizationID, Name, Data string
	Version, LastSequence          int64
}

func (groupRow) TableName() string { return "collaboration_groups" }

type participantRow struct{ OrganizationID, GroupID, ParticipantID, Kind string }

func (participantRow) TableName() string { return "collaboration_participants" }

type messageRow struct {
	ID, OrganizationID, GroupID, Data, RunID, AuthorKind string
	AuthorID, ClientKey                                  string
	Sequence                                             int64
	CreatedAt                                            time.Time
}

func (messageRow) TableName() string { return "collaboration_messages" }

type cursorRow struct {
	OrganizationID, GroupID, ActorID string
	Sequence                         int64
}

func (cursorRow) TableName() string { return "collaboration_read_cursors" }
func (s *Store) LockAccess(ctx context.Context, org string, write bool) error {
	db := s.db.WithContext(ctx)
	if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&accessRow{OrganizationID: org}).Error; e != nil {
		return e
	}
	strength := "SHARE"
	if write {
		strength = "UPDATE"
	}
	var row accessRow
	return db.Clauses(clause.Locking{Strength: strength}).Where("organization_id = ?", org).Take(&row).Error
}
func decodeGroup(r groupRow) (domain.Group, error) {
	var v domain.GroupState
	if e := json.Unmarshal([]byte(r.Data), &v); e != nil {
		return domain.Group{}, e
	}
	if v.ID != r.ID || v.OrganizationID != r.OrganizationID || v.Version != r.Version || v.Name != r.Name {
		return domain.Group{}, domain.ErrInvalid
	}
	return domain.RestoreGroup(v)
}
func (s *Store) Group(ctx context.Context, org, id string, lock bool) (domain.Group, error) {
	db := s.db.WithContext(ctx)
	if lock {
		db = db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	var r groupRow
	e := db.Where("organization_id = ? AND id = ?", org, id).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Group{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Group{}, e
	}
	return decodeGroup(r)
}
func (s *Store) InsertGroup(ctx context.Context, g domain.Group) error {
	v := g.Snapshot()
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if e = s.db.WithContext(ctx).Create(&groupRow{ID: v.ID, OrganizationID: v.OrganizationID, Name: v.Name, Data: string(data), Version: v.Version}).Error; e != nil {
		return e
	}
	return s.participants(ctx, v)
}
func (s *Store) participants(ctx context.Context, v domain.GroupState) error {
	db := s.db.WithContext(ctx)
	if e := db.Where("organization_id = ? AND group_id = ?", v.OrganizationID, v.ID).Delete(&participantRow{}).Error; e != nil {
		return e
	}
	rows := make([]participantRow, 0, len(v.Participants))
	for _, p := range v.Participants {
		rows = append(rows, participantRow{OrganizationID: v.OrganizationID, GroupID: v.ID, ParticipantID: p.ID, Kind: p.Kind})
	}
	return db.Create(&rows).Error
}
func (s *Store) SaveGroup(ctx context.Context, g domain.Group, expected int64) error {
	v := g.Snapshot()
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	r := s.db.WithContext(ctx).Model(&groupRow{}).Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Updates(map[string]any{"name": v.Name, "data": string(data), "version": v.Version})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return s.participants(ctx, v)
}
func (s *Store) GroupCount(ctx context.Context, org string) (n int64, e error) {
	e = s.db.WithContext(ctx).Model(&groupRow{}).Where("organization_id = ?", org).Count(&n).Error
	return
}
func (s *Store) ReadableGroups(ctx context.Context, org, actor string) (out []string, e error) {
	e = s.db.WithContext(ctx).Model(&participantRow{}).Where("organization_id = ? AND participant_id = ? AND kind = ?", org, actor, "human").Order("group_id").Limit(1001).Pluck("group_id", &out).Error
	if len(out) > 1000 {
		return nil, domain.ErrInvalid
	}
	return
}
func (s *Store) Groups(ctx context.Context, q application.Query) ([]application.GroupView, error) {
	db := s.db.WithContext(ctx).Model(&groupRow{}).Where("organization_id = ?", q.OrganizationID).Where("id IN (?)", s.db.Model(&participantRow{}).Select("group_id").Where("organization_id = ? AND participant_id = ? AND kind = ?", q.OrganizationID, q.ActorID, "human"))
	if q.Search != "" {
		pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search))
		db = db.Where("LOWER(name) LIKE ? ESCAPE '!'", "%"+pattern+"%")
	}
	var rows []groupRow
	if e := db.Order("id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]application.GroupView, 0, len(rows))
	for _, r := range rows {
		g, e := decodeGroup(r)
		if e != nil {
			return nil, e
		}
		v := g.Snapshot()
		seq, e := s.ReadSequence(ctx, q.OrganizationID, r.ID, q.ActorID)
		if e != nil {
			return nil, e
		}
		members := make([]application.Participant, 0, len(v.Participants))
		for _, p := range v.Participants {
			members = append(members, application.Participant{ID: p.ID, Kind: p.Kind})
		}
		out = append(out, application.GroupView{ID: v.ID, OrganizationID: v.OrganizationID, OwnerID: v.OwnerID, Name: v.Name, Avatar: v.Avatar, Announcement: v.Announcement, Participants: members, Version: v.Version, LastSequence: r.LastSequence, ReadSequence: seq})
	}
	return out, nil
}
func (s *Store) NextSequence(ctx context.Context, org, id string) (int64, error) {
	var r groupRow
	result := s.db.WithContext(ctx).Model(&r).Clauses(clause.Returning{Columns: []clause.Column{{Name: "last_sequence"}}}).Where("organization_id = ? AND id = ? AND last_sequence < ?", org, id, int64(9223372036854775806)).Update("last_sequence", gorm.Expr("last_sequence + 1"))
	if result.Error != nil {
		return 0, result.Error
	}
	if result.RowsAffected != 1 {
		return 0, domain.ErrConflict
	}
	return r.LastSequence, nil
}
func (s *Store) InsertMessage(ctx context.Context, m domain.Message, clientKey ...string) error {
	v := m.Snapshot()
	v.CreatedAt = v.CreatedAt.UTC().Truncate(time.Microsecond)
	data, e := json.Marshal(v)
	if e != nil {
		return e
	}
	key := ""
	if len(clientKey) > 0 {
		key = clientKey[0]
	}
	return s.db.WithContext(ctx).Create(&messageRow{ID: v.ID, OrganizationID: v.OrganizationID, GroupID: v.GroupID, Data: string(data), RunID: v.RunID, AuthorKind: v.AuthorKind, AuthorID: v.AuthorID, ClientKey: key, Sequence: v.Sequence, CreatedAt: v.CreatedAt}).Error
}
func decodeMessage(r messageRow) (domain.Message, error) {
	var v domain.MessageState
	if e := json.Unmarshal([]byte(r.Data), &v); e != nil {
		return domain.Message{}, e
	}
	if v.ID != r.ID || v.OrganizationID != r.OrganizationID || v.GroupID != r.GroupID || v.Sequence != r.Sequence || v.AuthorKind != r.AuthorKind || !v.CreatedAt.Equal(r.CreatedAt) {
		return domain.Message{}, domain.ErrInvalid
	}
	return domain.RestoreMessage(v)
}
func (s *Store) Message(ctx context.Context, org, group, id string) (domain.Message, error) {
	var r messageRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ? AND id = ?", org, group, id).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Message{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Message{}, e
	}
	return decodeMessage(r)
}
func (s *Store) MessageByRun(ctx context.Context, org, runID string) (domain.Message, error) {
	var r messageRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND run_id = ?", org, runID).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Message{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Message{}, e
	}
	return decodeMessage(r)
}

// MessageByKey returns the previously committed message for an idempotent retry.
// MessageByKey 返回幂等重试时此前已提交的消息。
func (s *Store) MessageByKey(ctx context.Context, org, group, author, clientKey string) (domain.Message, error) {
	var r messageRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ? AND author_id = ? AND client_key = ?", org, group, author, clientKey).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Message{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Message{}, e
	}
	return decodeMessage(r)
}

func (s *Store) Messages(ctx context.Context, q application.Query) ([]domain.Message, error) {
	db := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ?", q.OrganizationID, q.GroupID)
	if q.Before > 0 {
		db = db.Where("sequence < ?", q.Before)
	}
	var rows []messageRow
	if e := db.Order("sequence DESC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]domain.Message, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		m, e := decodeMessage(rows[i])
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, nil
}
func (s *Store) ReadSequence(ctx context.Context, org, group, actor string) (int64, error) {
	var r cursorRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ? AND actor_id = ?", org, group, actor).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return r.Sequence, e
}
func (s *Store) MarkRead(ctx context.Context, org, group, actor string, sequence int64) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "organization_id"}, {Name: "group_id"}, {Name: "actor_id"}}, DoUpdates: clause.Assignments(map[string]any{"sequence": gorm.Expr("CASE WHEN collaboration_read_cursors.sequence < ? THEN ? ELSE collaboration_read_cursors.sequence END", sequence, sequence)})}).Create(&cursorRow{OrganizationID: org, GroupID: group, ActorID: actor, Sequence: sequence}).Error
}
func (s *Store) LastSequence(ctx context.Context, org, group string) (int64, error) {
	var r groupRow
	e := s.db.WithContext(ctx).Select("last_sequence").Where("organization_id = ? AND id = ?", org, group).Take(&r).Error
	return r.LastSequence, e
}
