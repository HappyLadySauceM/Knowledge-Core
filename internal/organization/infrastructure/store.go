package infrastructure

import (
	"context"
	"errors"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"

	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct{ db *gorm.DB }

// NewStore binds repositories to a root connection or an explicit transaction.
// NewStore 将仓储绑定到根连接或显式事务。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type orgRow struct {
	ID                string `gorm:"primaryKey;type:uuid"`
	Name              string
	OwnerMembershipID *string `gorm:"type:uuid"`
	Version           int64
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (orgRow) TableName() string { return "organizations" }

type memberRow struct {
	ID             string `gorm:"primaryKey;type:uuid"`
	OrganizationID string `gorm:"type:uuid;uniqueIndex:ux_membership_org_user,priority:1;uniqueIndex:ux_membership_id_org,priority:1"`
	UserID         string `gorm:"type:uuid;uniqueIndex:ux_membership_org_user,priority:2"`
	Role           string
	Status         string
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (memberRow) TableName() string { return "memberships" }

func lock(q *gorm.DB, mode application.LockMode) *gorm.DB {
	switch mode {
	case application.SharedLock:
		return q.Clauses(clause.Locking{Strength: "SHARE"})
	case application.ExclusiveLock:
		return q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return q
}
func (s *Store) LoadOrganization(ctx context.Context, id string, mode application.LockMode) (domain.Organization, error) {
	var r orgRow
	if err := lock(s.db.WithContext(ctx), mode).First(&r, "id=?", id).Error; err != nil {
		return domain.Organization{}, notFound(err)
	}
	if r.OwnerMembershipID == nil {
		return domain.Organization{}, domain.ErrConflict
	}
	return domain.RestoreOrganization(domain.OrganizationState{ID: domain.OrganizationID(r.ID), Name: r.Name, OwnerMembershipID: domain.MembershipID(*r.OwnerMembershipID), Version: r.Version})
}
func (s *Store) InsertOrganization(ctx context.Context, o domain.Organization) error {
	v := o.Snapshot()
	owner := string(v.OwnerMembershipID)
	now := time.Now().UTC()
	if err := s.db.WithContext(ctx).Create(&orgRow{ID: string(v.ID), Name: v.Name, OwnerMembershipID: &owner, Version: v.Version, CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		return conflict(err)
	}
	return s.db.WithContext(ctx).Exec("INSERT INTO organization_topologies (organization_id) VALUES (?)", v.ID).Error
}
func (s *Store) MemberByUser(ctx context.Context, org, user string, mode application.LockMode) (domain.Membership, error) {
	var r memberRow
	if err := lock(s.db.WithContext(ctx), mode).First(&r, "organization_id=? AND user_id=?", org, user).Error; err != nil {
		return domain.Membership{}, notFound(err)
	}
	v := domain.MembershipState{ID: domain.MembershipID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), UserID: r.UserID, Role: domain.Role(r.Role), Status: domain.MembershipStatus(r.Status), Version: r.Version}
	return domain.RestoreMembership(v)
}
func (s *Store) InsertMembership(ctx context.Context, m domain.Membership) error {
	v := m.Snapshot()
	now := time.Now().UTC()
	return conflict(s.db.WithContext(ctx).Create(&memberRow{ID: string(v.ID), OrganizationID: string(v.OrganizationID), UserID: v.UserID, Role: string(v.Role), Status: string(v.Status), Version: v.Version, CreatedAt: now, UpdatedAt: now}).Error)
}
func (s *Store) Organizations(ctx context.Context, user string) ([]application.Organization, error) {
	out := make([]application.Organization, 0)
	err := s.db.WithContext(ctx).Table("organizations o").Select("o.id,o.name,CASE WHEN o.owner_membership_id=m.id THEN 'owner' ELSE m.role END AS role").Joins("JOIN memberships m ON m.organization_id=o.id").Where("m.user_id=? AND m.status='active'", user).Order("o.name,o.id").Scan(&out).Error
	return out, err
}
func notFound(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return err
}
func conflict(err error) error {
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return domain.ErrConflict
	}
	return err
}
func (s *Store) RequireEmptyDeployment(ctx context.Context) error {
	if s.db.Dialector.Name() == "postgres" {
		if err := s.db.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended('system:organization',0))").Error; err != nil {
			return err
		}
	}
	var count int64
	if err := s.db.WithContext(ctx).Model(&orgRow{}).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return domain.ErrConflict
	}
	return nil
}

func (s *Store) OwnerID(ctx context.Context) (string, error) {
	var id string
	err := s.db.WithContext(ctx).Table("organizations o").Select("m.user_id").Joins("JOIN memberships m ON m.organization_id=o.id AND m.id=o.owner_membership_id").Where("m.status='active'").Row().Scan(&id)
	return id, err
}

// OrganizationCount reads deployment cardinality for startup validation without mutating organizations.
// OrganizationCount 读取部署的组织数量用于启动校验，不修改组织数据。
func (s *Store) OrganizationCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&orgRow{}).Count(&count).Error
	return count, err
}
