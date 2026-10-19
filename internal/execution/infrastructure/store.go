package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"log/slog"
	"strings"
	"time"
)

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db} }

type queueRow struct {
	ID int `gorm:"primaryKey"`
}

func (queueRow) TableName() string { return "execution_queue" }

type taskRow struct {
	ID                                             string `gorm:"primaryKey"`
	OrganizationID, InitiatorID, Title, Data, Kind string
	Template                                       bool
	CreatedAt                                      time.Time
}

func (taskRow) TableName() string { return "execution_tasks" }

type runRow struct {
	ID                                                       string `gorm:"primaryKey"`
	OrganizationID, TaskID, Status, WorkerID, Data, Snapshot string
	Number, Fence                                            int64
	LeaseUntil, CreatedAt                                    time.Time
}

func (runRow) TableName() string { return "execution_runs" }

type operationRow struct {
	RunID, ID string `gorm:"primaryKey"`
	Data      string
	CreatedAt time.Time
}

func (operationRow) TableName() string { return "execution_operations" }

type artifactRow struct {
	RunID, ID string `gorm:"primaryKey"`
	Data      string
	CreatedAt time.Time
}

func (artifactRow) TableName() string { return "execution_artifacts" }
func (s *Store) Artifacts(ctx context.Context, runID string) (out []app.Artifact, err error) {
	var rows []artifactRow
	if err = s.db.WithContext(ctx).Where("run_id = ?", runID).Order("created_at,id").Limit(21).Find(&rows).Error; err != nil {
		return
	}
	if len(rows) > 20 {
		// Truncation keeps runs finishable when leftover data exceeds the retention limit.
		// 当遗留数据超过保留上限时，截断保持运行可以完成。
		rows = rows[:20]
		slog.Default().WarnContext(ctx, "execution artifacts exceed the retention limit; returning the first 20", "run_id", runID)
	}
	out = []app.Artifact{}
	for _, row := range rows {
		var a app.Artifact
		if e := json.Unmarshal([]byte(row.Data), &a); e != nil {
			return nil, e
		}
		a.ImportedAssetID, err = s.ImportedAsset(ctx, runID, a.ID)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return
}
func (s *Store) InsertArtifact(ctx context.Context, runID string, a app.Artifact) error {
	data, e := json.Marshal(a)
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&artifactRow{RunID: runID, ID: a.ID, Data: string(data), CreatedAt: a.CreatedAt}).Error
}

type checkpointRow struct {
	RunID, ID string `gorm:"primaryKey"`
	Data      []byte
}

func (checkpointRow) TableName() string { return "execution_checkpoints" }

type scheduleRow struct {
	ID                                                string `gorm:"primaryKey"`
	OrganizationID, InitiatorID, TaskID, Status, Data string
	Version                                           int64
	NextAt, CreatedAt                                 time.Time
}

func (scheduleRow) TableName() string { return "execution_schedules" }

type triggerRow struct {
	ScheduleID             string    `gorm:"primaryKey"`
	ScheduledAt            time.Time `gorm:"primaryKey"`
	RunID, Outcome, Reason string
	ProcessedAt            time.Time
}

func (triggerRow) TableName() string { return "execution_triggers" }
func translate(e error) error {
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return e
}
func changed(r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) LockQueue(ctx context.Context) error {
	db := s.db.WithContext(ctx)
	if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&queueRow{ID: 1}).Error; e != nil {
		return e
	}
	var q queueRow
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&q, 1).Error
}
func (s *Store) Counts(ctx context.Context) (active, queued int64, err error) {
	var rows []struct {
		Status string
		Total  int64
	}
	err = s.db.WithContext(ctx).Model(&runRow{}).Select("status,COUNT(*) AS total").Where("status IN ?", []string{"running", "queued"}).Group("status").Scan(&rows).Error
	for _, row := range rows {
		if row.Status == "running" {
			active = row.Total
		} else if row.Status == "queued" {
			queued = row.Total
		}
	}
	return
}
func (s *Store) InsertTask(ctx context.Context, t domain.Task, template bool) error {
	v := t.Snapshot()
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&taskRow{ID: v.ID, OrganizationID: v.OrganizationID, InitiatorID: v.InitiatorID, Title: v.Title, Data: string(b), Kind: v.Delegation.Kind, Template: template, CreatedAt: v.CreatedAt}).Error
}
func task(row taskRow) (domain.Task, error) {
	var v domain.TaskState
	if e := json.Unmarshal([]byte(row.Data), &v); e != nil {
		return domain.Task{}, e
	}
	if v.ID != row.ID || v.OrganizationID != row.OrganizationID || v.InitiatorID != row.InitiatorID {
		return domain.Task{}, domain.ErrInvalid
	}
	return domain.NewTask(v)
}
func (s *Store) Task(ctx context.Context, org, id string) (domain.Task, error) {
	var row taskRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Task{}, translate(e)
	}
	return task(row)
}
func (s *Store) Tasks(ctx context.Context, q app.Query) (out []domain.Task, err error) {
	db := s.db.WithContext(ctx).Where("organization_id = ? AND kind IN ('document','attachment') AND (template = ? OR id IN (SELECT task_id FROM execution_runs))", q.OrganizationID, false)
	if q.Status != "" {
		db = db.Where("EXISTS (SELECT 1 FROM execution_runs r WHERE r.task_id = execution_tasks.id AND r.status = ? AND r.number = (SELECT MAX(number) FROM execution_runs WHERE task_id = execution_tasks.id))", q.Status)
	}
	if !q.IncludeAll {
		db = db.Where("initiator_id = ?", q.ActorID)
	}
	if q.Search != "" {
		search := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search))
		db = db.Where("LOWER(title) LIKE ? ESCAPE '!'", "%"+search+"%")
	}
	var rows []taskRow
	if e := db.Order("created_at DESC, id").Limit(q.Limit).Offset(q.Offset).Find(&rows).Error; e != nil {
		return nil, e
	}
	for _, r := range rows {
		v, e := task(r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return
}
func run(row runRow) (app.RunRecord, error) {
	var v domain.RunState
	var snapshot app.Snapshot
	if e := json.Unmarshal([]byte(row.Data), &v); e != nil {
		return app.RunRecord{}, e
	}
	if e := json.Unmarshal([]byte(row.Snapshot), &snapshot); e != nil {
		return app.RunRecord{}, e
	}
	if v.ID != row.ID || v.TaskID != row.TaskID || v.OrganizationID != row.OrganizationID || v.Fence != row.Fence || v.Status != row.Status {
		return app.RunRecord{}, domain.ErrInvalid
	}
	r, e := domain.RestoreRun(v)
	return app.RunRecord{Run: r, Snapshot: snapshot}, e
}
func (s *Store) InsertRun(ctx context.Context, r domain.Run, snapshot app.Snapshot) error {
	v := r.Snapshot()
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	snap, e := json.Marshal(snapshot)
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&runRow{ID: v.ID, OrganizationID: v.OrganizationID, TaskID: v.TaskID, Status: v.Status, WorkerID: v.WorkerID, Number: v.Number, Fence: v.Fence, LeaseUntil: v.LeaseUntil, CreatedAt: v.CreatedAt, Data: string(b), Snapshot: string(snap)}).Error
}
func (s *Store) Run(ctx context.Context, org, id string) (app.RunRecord, error) {
	var row runRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return app.RunRecord{}, translate(e)
	}
	return run(row)
}
func runRows(rows []runRow) (out []app.RunRecord, err error) {
	for _, row := range rows {
		v, e := run(row)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return
}
func (s *Store) Runs(ctx context.Context, org, taskID string, offset, limit int) ([]app.RunRecord, error) {
	var rows []runRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND task_id = ?", org, taskID).Order("number DESC").Limit(limit).Offset(offset).Find(&rows).Error
	if e != nil {
		return nil, e
	}
	return runRows(rows)
}
func (s *Store) Latest(ctx context.Context, org, taskID string) (app.RunRecord, error) {
	var row runRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND task_id = ?", org, taskID).Order("number DESC").Take(&row).Error
	if e != nil {
		return app.RunRecord{}, translate(e)
	}
	return run(row)
}
func (s *Store) NextRunNumber(ctx context.Context, taskID string) (int64, error) {
	var row struct{ Value int64 }
	e := s.db.WithContext(ctx).Model(&runRow{}).Select("COALESCE(MAX(number),0) AS value").Where("task_id = ?", taskID).Scan(&row).Error
	return row.Value + 1, e
}
func (s *Store) SaveRun(ctx context.Context, r domain.Run, fence int64) error {
	v := r.Snapshot()
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return changed(s.db.WithContext(ctx).Model(&runRow{}).Where("id = ? AND fence = ?", v.ID, fence).Updates(map[string]any{"status": v.Status, "worker_id": v.WorkerID, "fence": v.Fence, "lease_until": v.LeaseUntil, "data": string(b)}))
}
func (s *Store) Queued(ctx context.Context, limit int) ([]app.RunRecord, error) {
	var rows []runRow
	e := s.db.WithContext(ctx).Where("status = ?", "queued").Order("created_at,id").Limit(limit).Find(&rows).Error
	if e != nil {
		return nil, e
	}
	return runRows(rows)
}
func (s *Store) Expired(ctx context.Context, now time.Time, limit int) ([]app.RunRecord, error) {
	var rows []runRow
	e := s.db.WithContext(ctx).Where("status = ? AND lease_until <= ?", "running", now.UTC()).Order("lease_until,id").Limit(limit).Find(&rows).Error
	if e != nil {
		return nil, e
	}
	return runRows(rows)
}
func (s *Store) Operation(ctx context.Context, runID, id string) (app.Operation, error) {
	var row operationRow
	if e := s.db.WithContext(ctx).Where("run_id = ? AND id = ?", runID, id).Take(&row).Error; e != nil {
		return app.Operation{}, translate(e)
	}
	var out app.Operation
	e := json.Unmarshal([]byte(row.Data), &out)
	return out, e
}
func (s *Store) Operations(ctx context.Context, runID string) (out []app.Operation, err error) {
	var rows []operationRow
	if err = s.db.WithContext(ctx).Where("run_id = ?", runID).Order("created_at,id").Limit(21).Find(&rows).Error; err != nil {
		return
	}
	if len(rows) > 20 {
		// Truncation keeps the queue usable when leftover data exceeds the retention limit.
		// 当遗留数据超过保留上限时，截断保持队列可用。
		rows = rows[:20]
		slog.Default().WarnContext(ctx, "execution operations exceed the retention limit; returning the first 20", "run_id", runID)
	}
	for _, row := range rows {
		var op app.Operation
		if e := json.Unmarshal([]byte(row.Data), &op); e != nil {
			return nil, e
		}
		out = append(out, op)
	}
	return
}
func (s *Store) InsertOperation(ctx context.Context, runID string, op app.Operation) error {
	data, e := json.Marshal(op)
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&operationRow{RunID: runID, ID: op.ID, Data: string(data), CreatedAt: op.CreatedAt}).Error
}
func (s *Store) Checkpoint(ctx context.Context, runID, id string) ([]byte, bool, error) {
	var row checkpointRow
	e := s.db.WithContext(ctx).Where("run_id = ? AND id = ?", runID, id).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return nil, false, nil
	}
	return append([]byte(nil), row.Data...), e == nil, e
}
func (s *Store) SaveCheckpoint(ctx context.Context, runID, id string, data []byte) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "run_id"}, {Name: "id"}}, DoUpdates: clause.AssignmentColumns([]string{"data"})}).Create(&checkpointRow{RunID: runID, ID: id, Data: append([]byte(nil), data...)}).Error
}
func schedule(row scheduleRow) (domain.Schedule, error) {
	var state domain.ScheduleState
	if e := json.Unmarshal([]byte(row.Data), &state); e != nil {
		return domain.Schedule{}, e
	}
	if state.ID != row.ID || state.Version != row.Version || state.Status != row.Status {
		return domain.Schedule{}, domain.ErrInvalid
	}
	return domain.RestoreSchedule(state)
}
func (s *Store) InsertSchedule(ctx context.Context, v domain.Schedule) error {
	state := v.Snapshot()
	b, e := json.Marshal(state)
	if e != nil {
		return e
	}
	return s.db.WithContext(ctx).Create(&scheduleRow{ID: state.ID, TaskID: state.TaskID, OrganizationID: state.OrganizationID, InitiatorID: state.InitiatorID, Status: state.Status, Version: state.Version, NextAt: state.NextAt, CreatedAt: state.CreatedAt, Data: string(b)}).Error
}
func (s *Store) Schedule(ctx context.Context, org, id string) (domain.Schedule, error) {
	var row scheduleRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Schedule{}, translate(e)
	}
	return schedule(row)
}
func (s *Store) Schedules(ctx context.Context, q app.Query) (out []domain.Schedule, err error) {
	db := s.db.WithContext(ctx).Where("organization_id = ?", q.OrganizationID)
	if !q.IncludeAll {
		db = db.Where("initiator_id = ?", q.ActorID)
	}
	var rows []scheduleRow
	if err = db.Order("created_at DESC,id").Limit(q.Limit).Offset(q.Offset).Find(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		v, e := schedule(row)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return
}
func (s *Store) DueSchedules(ctx context.Context, now time.Time, limit int) (out []domain.Schedule, err error) {
	var rows []scheduleRow
	if err = s.db.WithContext(ctx).Where("status = ? AND next_at <= ?", "active", now.UTC()).Order("next_at,id").Limit(limit).Find(&rows).Error; err != nil {
		return
	}
	for _, row := range rows {
		v, e := schedule(row)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return
}
func (s *Store) SaveSchedule(ctx context.Context, v domain.Schedule, expected int64) error {
	state := v.Snapshot()
	data, e := json.Marshal(state)
	if e != nil {
		return e
	}
	return changed(s.db.WithContext(ctx).Model(&scheduleRow{}).Where("id = ? AND version = ?", state.ID, expected).Updates(map[string]any{"status": state.Status, "version": state.Version, "next_at": state.NextAt, "data": string(data)}))
}
func (s *Store) InsertTrigger(ctx context.Context, v app.Trigger) error {
	return s.db.WithContext(ctx).Create(&triggerRow{ScheduleID: v.ScheduleID, ScheduledAt: v.ScheduledAt, ProcessedAt: v.ProcessedAt, RunID: v.RunID, Outcome: v.Outcome, Reason: v.Reason}).Error
}
func (s *Store) Triggers(ctx context.Context, id string, offset, limit int) (out []app.Trigger, err error) {
	var rows []triggerRow
	if err = s.db.WithContext(ctx).Where("schedule_id = ?", id).Order("scheduled_at DESC").Limit(limit).Offset(offset).Find(&rows).Error; err != nil {
		return
	}
	for _, v := range rows {
		out = append(out, app.Trigger{ScheduleID: v.ScheduleID, ScheduledAt: v.ScheduledAt, ProcessedAt: v.ProcessedAt, RunID: v.RunID, Outcome: v.Outcome, Reason: v.Reason})
	}
	return
}

var _ app.Repository = (*Store)(nil)
