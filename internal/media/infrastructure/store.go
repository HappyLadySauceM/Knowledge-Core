// Package infrastructure persists attachment-owned metadata and immutable byte locations.
// Package infrastructure 持久化附件自有元数据和不可变字节位置。
package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type assetRow struct {
	ID                                                                       string `gorm:"primaryKey"`
	OrganizationID, OwnerID, Name, MIME, Kind, Visibility, ObjectKey, Digest string
	Size, Generation                                                         int64
}

func (assetRow) TableName() string { return "media_assets" }

type poolRow struct {
	OrganizationID                         string `gorm:"primaryKey"`
	UsedBytes, ReservedBytes, StagingBytes int64
}

func (poolRow) TableName() string { return "media_pools" }

type uploadRow struct {
	ID                                                       string `gorm:"primaryKey"`
	ActorID, OrganizationID, AssetID, Name, ObjectKey, State string
	Size, Delta, StagingSize, ExpectedGeneration             int64
	ConfirmPublicReplacement                                 bool
	TextEdit                                                 bool
	ExpiresAt                                                time.Time
	Digest, MIME, Kind                                       string
	SourceGroups                                             string
}

func (uploadRow) TableName() string { return "media_uploads" }

type objectRow struct {
	ObjectKey      string `gorm:"primaryKey"`
	OrganizationID string
	StagingCharge  int64
	RetiredAt      *time.Time
}

func (objectRow) TableName() string { return "media_objects" }

type referenceRow struct {
	OrganizationID, Kind, ConsumerID, Slot, AssetID string
	Public                                          bool
}

func (referenceRow) TableName() string { return "media_references" }

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db} }
func wrap(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return application.ErrNotFound
	}
	return err
}
func changed(result *gorm.DB) error {
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}
func fromRow(r assetRow) (domain.Asset, error) {
	return domain.New(domain.AssetState{ID: r.ID, OrganizationID: r.OrganizationID, OwnerID: r.OwnerID, Name: r.Name, MIME: r.MIME, Kind: r.Kind, Visibility: r.Visibility, ObjectKey: r.ObjectKey, Digest: r.Digest, Size: r.Size, Generation: r.Generation})
}
func toRow(a domain.Asset) assetRow {
	s := a.Snapshot()
	return assetRow{ID: s.ID, OrganizationID: s.OrganizationID, OwnerID: s.OwnerID, Name: s.Name, MIME: s.MIME, Kind: s.Kind, Visibility: s.Visibility, ObjectKey: s.ObjectKey, Digest: s.Digest, Size: s.Size, Generation: s.Generation}
}
func (s *Store) LockPool(ctx context.Context, org string) error {
	db := s.db.WithContext(ctx)
	if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&poolRow{OrganizationID: org}).Error; e != nil {
		return e
	}
	var p poolRow
	return db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id = ?", org).Take(&p).Error
}
func (s *Store) Load(ctx context.Context, org, id string) (domain.Asset, error) {
	var r assetRow
	q := s.db.WithContext(ctx).Where("id = ?", id)
	if org != "" {
		q = q.Where("organization_id = ?", org)
	}
	if e := q.Take(&r).Error; e != nil {
		return domain.Asset{}, wrap(e)
	}
	return fromRow(r)
}
func (s *Store) readable(ctx context.Context, q application.Query) *gorm.DB {
	db := s.db.WithContext(ctx).Model(&assetRow{}).Where("organization_id = ?", q.OrganizationID)
	if q.IDs != nil {
		db = db.Where("id IN ?", q.IDs)
	}
	if !q.IncludeAll {
		db = db.Where("visibility = ? OR owner_id = ?", "public", q.ActorID)
	}
	if q.Search != "" {
		term := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search))
		db = db.Where("LOWER(name) LIKE ? ESCAPE '!'", "%"+term+"%")
	}
	if q.Kind != "" {
		db = db.Where("kind = ?", q.Kind)
	}
	if q.Visibility != "" {
		db = db.Where("visibility = ?", q.Visibility)
	}
	restricted := s.db.Model(&sourceRow{}).Select("1").Where("media_provenance.organization_id = media_assets.organization_id AND media_provenance.asset_id = media_assets.id")
	if len(q.ReadableGroups) > 0 {
		restricted = restricted.Where("group_id NOT IN ?", q.ReadableGroups)
	}
	return db.Where("NOT EXISTS (?)", restricted)
}
func (s *Store) List(ctx context.Context, q application.Query) ([]domain.Asset, error) {
	db := s.readable(ctx, q)
	var rows []assetRow
	if e := db.Order("id ASC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	items := make([]domain.Asset, 0, len(rows))
	for _, r := range rows {
		a, e := fromRow(r)
		if e != nil {
			return nil, e
		}
		items = append(items, a)
	}
	return items, nil
}
func (s *Store) Insert(ctx context.Context, a domain.Asset) error {
	r := toRow(a)
	return s.db.WithContext(ctx).Create(&r).Error
}
func (s *Store) Save(ctx context.Context, a domain.Asset, expected int64) error {
	r := toRow(a)
	return changed(s.db.WithContext(ctx).Model(&assetRow{}).Where("id = ? AND organization_id = ? AND generation = ?", r.ID, r.OrganizationID, expected).Select("*").Updates(&r))
}
func (s *Store) Delete(ctx context.Context, org, id string, expected int64) error {
	a, e := s.Load(ctx, org, id)
	if e != nil {
		return e
	}
	state := a.Snapshot()
	db := s.db.WithContext(ctx)
	if e = changed(db.Where("id = ? AND organization_id = ? AND generation = ?", id, org, expected).Delete(&assetRow{})); e != nil {
		return e
	}
	if e = db.Model(&poolRow{}).Where("organization_id = ?", org).Updates(map[string]any{"used_bytes": gorm.Expr("used_bytes - ?", state.Size), "staging_bytes": gorm.Expr("staging_bytes + ?", state.Size)}).Error; e != nil {
		return e
	}
	return db.Model(&objectRow{}).Where("object_key = ?", state.ObjectKey).Updates(map[string]any{"retired_at": time.Now().UTC(), "staging_charge": state.Size}).Error
}
func (s *Store) Reserve(ctx context.Context, u application.Upload, quota, staging int64) error {
	db := s.db.WithContext(ctx)
	var n int64
	if e := db.Model(&uploadRow{}).Where("organization_id = ?", u.OrganizationID).Count(&n).Error; e != nil {
		return e
	}
	if n >= 30 {
		return application.ErrQuota
	}
	r := db.Model(&poolRow{}).Where("organization_id = ? AND used_bytes + reserved_bytes + ? <= ? AND used_bytes + staging_bytes + ? <= ?", u.OrganizationID, u.Delta, quota, u.StagingSize, staging).Updates(map[string]any{"reserved_bytes": gorm.Expr("reserved_bytes + ?", u.Delta), "staging_bytes": gorm.Expr("staging_bytes + ?", u.StagingSize)})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return application.ErrQuota
	}
	if e := db.Create(&objectRow{ObjectKey: u.ObjectKey, OrganizationID: u.OrganizationID, StagingCharge: u.StagingSize}).Error; e != nil {
		return e
	}
	groups, e := json.Marshal(u.SourceGroups)
	if e != nil {
		return e
	}
	return db.Create(&uploadRow{SourceGroups: string(groups), ID: u.ID, ActorID: u.ActorID, OrganizationID: u.OrganizationID, AssetID: u.AssetID, Name: u.Name, ObjectKey: u.ObjectKey, State: u.State, Size: u.Size, Delta: u.Delta, StagingSize: u.StagingSize, ExpectedGeneration: u.ExpectedGeneration, ConfirmPublicReplacement: u.ConfirmPublicReplacement, TextEdit: u.TextEdit, ExpiresAt: u.ExpiresAt}).Error
}
func upload(r uploadRow) (application.Upload, error) {
	var groups []string
	if e := json.Unmarshal([]byte(r.SourceGroups), &groups); e != nil {
		return application.Upload{}, e
	}
	return application.Upload{SourceGroups: groups, ID: r.ID, ActorID: r.ActorID, OrganizationID: r.OrganizationID, AssetID: r.AssetID, Name: r.Name, ObjectKey: r.ObjectKey, State: r.State, Size: r.Size, Delta: r.Delta, StagingSize: r.StagingSize, ExpectedGeneration: r.ExpectedGeneration, ConfirmPublicReplacement: r.ConfirmPublicReplacement, TextEdit: r.TextEdit, ExpiresAt: r.ExpiresAt, ObjectInfo: application.ObjectInfo{Size: r.Size, Digest: r.Digest, MIME: r.MIME, Kind: r.Kind}}, nil
}
func (s *Store) Upload(ctx context.Context, org, actor, id string) (application.Upload, error) {
	var r uploadRow
	e := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND organization_id = ? AND actor_id = ?", id, org, actor).Take(&r).Error
	if e != nil {
		return application.Upload{}, wrap(e)
	}
	return upload(r)
}
func (s *Store) Claim(ctx context.Context, org, actor, id string, now time.Time) (application.Upload, error) {
	u, e := s.Upload(ctx, org, actor, id)
	if e != nil {
		return u, e
	}
	if u.State != "pending" || !now.Before(u.ExpiresAt) {
		return u, application.ErrConflict
	}
	e = changed(s.db.WithContext(ctx).Model(&uploadRow{}).Where("id = ? AND state = ?", id, "pending").Update("state", "writing"))
	u.State = "writing"
	return u, e
}
func (s *Store) Stage(ctx context.Context, u application.Upload, info application.ObjectInfo) error {
	if info.Size != u.Size {
		return domain.ErrInvalid
	}
	return changed(s.db.WithContext(ctx).Model(&uploadRow{}).Where("id = ? AND state = ? AND digest = ?", u.ID, "writing", "").Updates(map[string]any{"digest": info.Digest, "mime": info.MIME, "kind": info.Kind}))
}
func (s *Store) Finish(ctx context.Context, u application.Upload, a domain.Asset, oldSize int64) error {
	db := s.db.WithContext(ctx)
	state := a.Snapshot()
	if u.ExpectedGeneration == 0 {
		if e := s.Insert(ctx, a); e != nil {
			return e
		}
	} else {
		old, e := s.Load(ctx, u.OrganizationID, u.AssetID)
		if e != nil {
			return e
		}
		if e = s.Save(ctx, a, u.ExpectedGeneration); e != nil {
			return e
		}
		if e = db.Model(&objectRow{}).Where("object_key = ?", old.Snapshot().ObjectKey).Updates(map[string]any{"retired_at": time.Now().UTC(), "staging_charge": oldSize}).Error; e != nil {
			return e
		}
	}
	if e := changed(db.Where("id = ? AND state = ?", u.ID, "writing").Delete(&uploadRow{})); e != nil {
		return e
	}
	if e := db.Model(&objectRow{}).Where("object_key = ?", u.ObjectKey).Update("staging_charge", 0).Error; e != nil {
		return e
	}
	return db.Model(&poolRow{}).Where("organization_id = ?", u.OrganizationID).Updates(map[string]any{"used_bytes": gorm.Expr("used_bytes + ?", state.Size-oldSize), "reserved_bytes": gorm.Expr("reserved_bytes - ?", u.Delta), "staging_bytes": gorm.Expr("staging_bytes - ?", u.StagingSize-oldSize)}).Error
}
func (s *Store) Abandon(ctx context.Context, u application.Upload, now time.Time) error {
	db := s.db.WithContext(ctx)
	r := db.Where("id = ? AND organization_id = ?", u.ID, u.OrganizationID).Delete(&uploadRow{})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return nil
	}
	if e := db.Model(&poolRow{}).Where("organization_id = ?", u.OrganizationID).Update("reserved_bytes", gorm.Expr("reserved_bytes - ?", u.Delta)).Error; e != nil {
		return e
	}
	return db.Model(&objectRow{}).Where("object_key = ?", u.ObjectKey).Update("retired_at", now).Error
}
func (s *Store) ReferenceCount(ctx context.Context, id string, public bool) (int64, error) {
	q := s.db.WithContext(ctx).Model(&referenceRow{}).Where("asset_id = ?", id)
	if public {
		q = q.Where("public = ?", true)
	}
	var n int64
	e := q.Count(&n).Error
	return n, e
}
func (s *Store) References(ctx context.Context, id string) ([]application.ReferenceView, error) {
	var rows []referenceRow
	e := s.db.WithContext(ctx).Where("asset_id = ?", id).Order("kind, consumer_id, slot").Limit(100).Find(&rows).Error
	out := make([]application.ReferenceView, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.ReferenceView{Kind: r.Kind, ConsumerID: r.ConsumerID, Slot: r.Slot, Public: r.Public})
	}
	return out, e
}
func (s *Store) ReplaceReferences(ctx context.Context, org, kind, id, slot string, ids []string, public bool) error {
	db := s.db.WithContext(ctx)
	if e := db.Where("organization_id = ? AND kind = ? AND consumer_id = ? AND slot = ?", org, kind, id, slot).Delete(&referenceRow{}).Error; e != nil {
		return e
	}
	for _, asset := range ids {
		if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&referenceRow{OrganizationID: org, Kind: kind, ConsumerID: id, Slot: slot, AssetID: asset, Public: public}).Error; e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) RemoveReferences(ctx context.Context, org, kind, id string) error {
	return s.db.WithContext(ctx).Where("organization_id = ? AND kind = ? AND consumer_id = ?", org, kind, id).Delete(&referenceRow{}).Error
}
func (s *Store) Expired(ctx context.Context, now time.Time, limit int) ([]application.Upload, error) {
	var rows []uploadRow
	e := s.db.WithContext(ctx).Where("expires_at <= ?", now).Order("organization_id, id").Limit(limit).Find(&rows).Error
	out := make([]application.Upload, 0, len(rows))
	for _, r := range rows {
		u, err := upload(r)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, e
}
func (s *Store) Garbage(ctx context.Context, before time.Time, limit int) ([]string, error) {
	var rows []objectRow
	e := s.db.WithContext(ctx).Where("retired_at IS NOT NULL AND retired_at < ?", before).Order("object_key").Limit(limit).Find(&rows).Error
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ObjectKey)
	}
	return out, e
}
func (s *Store) RemoveGarbage(ctx context.Context, key string) error {
	db := s.db.WithContext(ctx)
	var row objectRow
	if e := db.Where("object_key = ? AND retired_at IS NOT NULL", key).Take(&row).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil
		}
		return e
	}
	if e := s.LockPool(ctx, row.OrganizationID); e != nil {
		return e
	}
	result := db.Where("object_key = ? AND retired_at IS NOT NULL", key).Delete(&objectRow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}
	return db.Model(&poolRow{}).Where("organization_id = ?", row.OrganizationID).Update("staging_bytes", gorm.Expr("staging_bytes - ?", row.StagingCharge)).Error
}
func (s *Store) Count(ctx context.Context, q application.Query) (int64, error) {
	var n int64
	err := s.readable(ctx, q).Count(&n).Error
	return n, err
}
