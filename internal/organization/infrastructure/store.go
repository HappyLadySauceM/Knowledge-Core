package infrastructure

import (
	"context"
	"errors"
	"math"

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

type departmentRow struct {
	ID             string  `gorm:"primaryKey;type:uuid;uniqueIndex:ux_department_id_org,priority:1"`
	OrganizationID string  `gorm:"type:uuid;uniqueIndex:ux_department_id_org,priority:2"`
	ParentID       *string `gorm:"type:uuid"`
	Name           string
	SortOrder      int
	Version        int64
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (departmentRow) TableName() string { return "departments" }

type membershipDepartment struct {
	OrganizationID string `gorm:"type:uuid;uniqueIndex:ux_member_department,priority:1"`
	MembershipID   string `gorm:"type:uuid;uniqueIndex:ux_member_department,priority:2"`
	DepartmentID   string `gorm:"type:uuid;uniqueIndex:ux_member_department,priority:3"`
	IsPrimary      bool
}

func (membershipDepartment) TableName() string { return "membership_departments" }

type invitationRow struct {
	ID             string `gorm:"primaryKey;type:uuid"`
	OrganizationID string `gorm:"type:uuid;index"`
	Email          string
	Role           string
	InvitedBy      string `gorm:"type:uuid"`
	TokenHash      string `gorm:"uniqueIndex"`
	ExpiresAt      time.Time
	AcceptedAt     *time.Time
	RevokedAt      *time.Time
	Version        int64
	CreatedAt      time.Time
}

func (invitationRow) TableName() string { return "organization_invitations" }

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
func (s *Store) SaveOrganization(ctx context.Context, o domain.Organization) error {
	v := o.Snapshot()
	if v.Version == math.MaxInt64 {
		return domain.ErrConflict
	}
	return changed(s.db.WithContext(ctx).Model(&orgRow{}).Where("id=? AND version=?", v.ID, v.Version).Updates(map[string]any{"name": v.Name, "owner_membership_id": v.OwnerMembershipID, "version": v.Version + 1, "updated_at": time.Now().UTC()}))
}
func (s *Store) LockTopology(ctx context.Context, org string, mode application.LockMode) error {
	var row struct{ OrganizationID string }
	return notFound(lock(s.db.WithContext(ctx).Table("organization_topologies"), mode).Select("organization_id").Where("organization_id=?", org).Take(&row).Error)
}
func (s *Store) LoadMembers(ctx context.Context, org, actor, target string, mode application.LockMode) ([]domain.Membership, error) {
	var rows []memberRow
	if err := lock(s.db.WithContext(ctx), mode).Where("organization_id=? AND (user_id=? OR id=?)", org, actor, nullableID(target)).Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]domain.Membership, 0, len(rows))
	for _, r := range rows {
		m, err := s.restoreMember(ctx, r)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}
func nullableID(id string) any {
	if id == "" {
		return nil
	}
	return id
}
func (s *Store) MemberByUser(ctx context.Context, org, user string, mode application.LockMode) (domain.Membership, error) {
	var r memberRow
	if err := lock(s.db.WithContext(ctx), mode).First(&r, "organization_id=? AND user_id=?", org, user).Error; err != nil {
		return domain.Membership{}, notFound(err)
	}
	return s.restoreMember(ctx, r)
}
func (s *Store) restoreMember(ctx context.Context, r memberRow) (domain.Membership, error) {
	var links []membershipDepartment
	if err := s.db.WithContext(ctx).Where("organization_id=? AND membership_id=?", r.OrganizationID, r.ID).Order("department_id").Find(&links).Error; err != nil {
		return domain.Membership{}, err
	}
	v := domain.MembershipState{ID: domain.MembershipID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), UserID: r.UserID, Role: domain.Role(r.Role), Status: domain.MembershipStatus(r.Status), Version: r.Version}
	for _, l := range links {
		v.DepartmentIDs = append(v.DepartmentIDs, domain.DepartmentID(l.DepartmentID))
		if l.IsPrimary {
			v.PrimaryDepartmentID = domain.DepartmentID(l.DepartmentID)
		}
	}
	return domain.RestoreMembership(v)
}
func (s *Store) InsertMembership(ctx context.Context, m domain.Membership) error {
	v := m.Snapshot()
	now := time.Now().UTC()
	return conflict(s.db.WithContext(ctx).Create(&memberRow{ID: string(v.ID), OrganizationID: string(v.OrganizationID), UserID: v.UserID, Role: string(v.Role), Status: string(v.Status), Version: v.Version, CreatedAt: now, UpdatedAt: now}).Error)
}
func (s *Store) SaveMembership(ctx context.Context, m domain.Membership) error {
	v := m.Snapshot()
	if v.Version == math.MaxInt64 {
		return domain.ErrConflict
	}
	if err := changed(s.db.WithContext(ctx).Model(&memberRow{}).Where("id=? AND organization_id=? AND version=?", v.ID, v.OrganizationID, v.Version).Updates(map[string]any{"role": v.Role, "status": v.Status, "version": v.Version + 1, "updated_at": time.Now().UTC()})); err != nil {
		return err
	}
	if err := s.db.WithContext(ctx).Where("organization_id=? AND membership_id=?", v.OrganizationID, v.ID).Delete(&membershipDepartment{}).Error; err != nil {
		return err
	}
	links := make([]membershipDepartment, 0, len(v.DepartmentIDs))
	for _, id := range v.DepartmentIDs {
		links = append(links, membershipDepartment{OrganizationID: string(v.OrganizationID), MembershipID: string(v.ID), DepartmentID: string(id), IsPrimary: id == v.PrimaryDepartmentID})
	}
	if len(links) == 0 {
		return nil
	}
	return s.db.WithContext(ctx).Create(&links).Error
}
func (s *Store) LoadDepartment(ctx context.Context, org, id string) (domain.Department, error) {
	var r departmentRow
	if err := s.db.WithContext(ctx).First(&r, "organization_id=? AND id=?", org, id).Error; err != nil {
		return domain.Department{}, notFound(err)
	}
	return restoreDepartment(r)
}
func restoreDepartment(r departmentRow) (domain.Department, error) {
	var parent domain.DepartmentID
	if r.ParentID != nil {
		parent = domain.DepartmentID(*r.ParentID)
	}
	return domain.RestoreDepartment(domain.DepartmentState{ID: domain.DepartmentID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), ParentID: parent, Name: r.Name, SortOrder: r.SortOrder, Version: r.Version})
}

const maxAncestorCount = 1024

// Ancestors reads at most 1024 same-organization nodes and returns them nearest-parent first.
// Ancestors 最多读取 1024 个同组织节点，并按最近父节点优先返回。
// Empty parents have no ancestors. Missing or repeated nodes stop reconstruction;
// DepartmentHierarchyPolicy rejects the resulting incomplete chain. Oversized reads
// return ErrInvalid without truncating, and database cancellation errors are preserved.
// 空父节点没有祖先。缺失或重复节点停止重建，由 DepartmentHierarchyPolicy 拒绝不完整链；
// 超限读取返回 ErrInvalid，不截断后继续处理；数据库取消错误保持原样。
func (s *Store) Ancestors(ctx context.Context, org, parent string) ([]domain.DepartmentState, error) {
	if parent == "" {
		return nil, nil
	}
	var rows []departmentRow
	const query = `WITH RECURSIVE ancestors AS (
 SELECT id,organization_id,parent_id,name,sort_order,version
 FROM departments WHERE organization_id=? AND id=?
 UNION
 SELECT p.id,p.organization_id,p.parent_id,p.name,p.sort_order,p.version
 FROM departments p JOIN ancestors a ON p.id=a.parent_id AND p.organization_id=a.organization_id
) SELECT id,organization_id,parent_id,name,sort_order,version FROM ancestors LIMIT ?`
	// UNION deduplicates immutable row facts, making traversal finite even for corrupt cycles.
	// UNION 对固定的行事实去重，使损坏环路的遍历也能够结束。
	if err := s.db.WithContext(ctx).Raw(query, org, parent, maxAncestorCount+1).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) > maxAncestorCount {
		return nil, domain.ErrInvalid
	}
	byID := make(map[string]departmentRow, len(rows))
	for _, row := range rows {
		byID[row.ID] = row
	}
	out := make([]domain.DepartmentState, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for next := parent; next != "" && !seen[next]; {
		row, ok := byID[next]
		if !ok {
			break
		}
		d, err := restoreDepartment(row)
		if err != nil {
			return nil, err
		}
		out = append(out, d.Snapshot())
		seen[next] = true
		next = ""
		if row.ParentID != nil {
			next = *row.ParentID
		}
	}
	return out, nil
}
func (s *Store) DepartmentReferences(ctx context.Context, org, id string) (bool, bool, error) {
	var children, members int64
	if err := s.db.WithContext(ctx).Model(&departmentRow{}).Where("organization_id=? AND parent_id=?", org, id).Count(&children).Error; err != nil {
		return false, false, err
	}
	err := s.db.WithContext(ctx).Model(&membershipDepartment{}).Where("organization_id=? AND department_id=?", org, id).Count(&members).Error
	return children > 0, members > 0, err
}
func (s *Store) InsertDepartment(ctx context.Context, d domain.Department) error {
	v := d.Snapshot()
	var parent *string
	if v.ParentID != "" {
		p := string(v.ParentID)
		parent = &p
	}
	now := time.Now().UTC()
	return conflict(s.db.WithContext(ctx).Create(&departmentRow{ID: string(v.ID), OrganizationID: string(v.OrganizationID), ParentID: parent, Name: v.Name, SortOrder: v.SortOrder, Version: v.Version, CreatedAt: now, UpdatedAt: now}).Error)
}
func (s *Store) SaveDepartment(ctx context.Context, d domain.Department) error {
	v := d.Snapshot()
	if v.Version == math.MaxInt64 {
		return domain.ErrConflict
	}
	return changed(s.db.WithContext(ctx).Model(&departmentRow{}).Where("organization_id=? AND id=? AND version=?", v.OrganizationID, v.ID, v.Version).Updates(map[string]any{"parent_id": nullableID(string(v.ParentID)), "name": v.Name, "sort_order": v.SortOrder, "version": v.Version + 1, "updated_at": time.Now().UTC()}))
}
func (s *Store) RemoveDepartment(ctx context.Context, org, id string) error {
	return changed(s.db.WithContext(ctx).Where("organization_id=? AND id=?", org, id).Delete(&departmentRow{}))
}
func (s *Store) LoadInvitation(ctx context.Context, org, id string, mode application.LockMode) (domain.Invitation, error) {
	var r invitationRow
	if err := lock(s.db.WithContext(ctx), mode).First(&r, "organization_id=? AND id=?", org, id).Error; err != nil {
		return domain.Invitation{}, notFound(err)
	}
	return restoreInvitation(r)
}
func (s *Store) InvitationByDigest(ctx context.Context, hash string, mode application.LockMode) (domain.Invitation, error) {
	var r invitationRow
	if err := lock(s.db.WithContext(ctx), mode).First(&r, "token_hash=?", hash).Error; err != nil {
		return domain.Invitation{}, notFound(err)
	}
	return restoreInvitation(r)
}
func restoreInvitation(r invitationRow) (domain.Invitation, error) {
	var accepted, revoked *int64
	if r.AcceptedAt != nil {
		n := r.AcceptedAt.Unix()
		accepted = &n
	}
	if r.RevokedAt != nil {
		n := r.RevokedAt.Unix()
		revoked = &n
	}
	return domain.RestoreInvitation(domain.InvitationState{ID: domain.InvitationID(r.ID), OrganizationID: domain.OrganizationID(r.OrganizationID), Email: r.Email, Role: domain.Role(r.Role), TokenHash: r.TokenHash, InvitedBy: domain.MembershipID(r.InvitedBy), ExpiresAt: r.ExpiresAt.Unix(), AcceptedAt: accepted, RevokedAt: revoked, Version: r.Version})
}
func (s *Store) InsertInvitation(ctx context.Context, i domain.Invitation) error {
	v := i.Snapshot()
	return conflict(s.db.WithContext(ctx).Create(&invitationRow{ID: string(v.ID), OrganizationID: string(v.OrganizationID), Email: v.Email, Role: string(v.Role), InvitedBy: string(v.InvitedBy), TokenHash: v.TokenHash, ExpiresAt: time.Unix(v.ExpiresAt, 0).UTC(), Version: v.Version, CreatedAt: time.Now().UTC()}).Error)
}
func (s *Store) SaveInvitation(ctx context.Context, i domain.Invitation) error {
	v := i.Snapshot()
	if v.Version == math.MaxInt64 {
		return domain.ErrConflict
	}
	var accepted, revoked *time.Time
	if v.AcceptedAt != nil {
		n := time.Unix(*v.AcceptedAt, 0).UTC()
		accepted = &n
	}
	if v.RevokedAt != nil {
		n := time.Unix(*v.RevokedAt, 0).UTC()
		revoked = &n
	}
	return changed(s.db.WithContext(ctx).Model(&invitationRow{}).Where("id=? AND organization_id=? AND version=?", v.ID, v.OrganizationID, v.Version).Updates(map[string]any{"accepted_at": accepted, "revoked_at": revoked, "version": v.Version + 1}))
}
func (s *Store) Organizations(ctx context.Context, user string) ([]application.Organization, error) {
	out := make([]application.Organization, 0)
	err := s.db.WithContext(ctx).Table("organizations o").Select("o.id,o.name,CASE WHEN o.owner_membership_id=m.id THEN 'owner' ELSE m.role END AS role").Joins("JOIN memberships m ON m.organization_id=o.id").Where("m.user_id=? AND m.status='active'", user).Order("o.name,o.id").Scan(&out).Error
	return out, err
}
func (s *Store) Members(ctx context.Context, org string, offset, limit int) ([]application.Member, int64, error) {
	var count int64
	if err := s.db.WithContext(ctx).Model(&memberRow{}).Where("organization_id=?", org).Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []memberRow
	if err := s.db.WithContext(ctx).Where("organization_id=?", org).Order("id").Offset(offset).Limit(limit).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	out := make([]application.Member, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
		out = append(out, application.Member{ID: r.ID, UserID: r.UserID, Role: r.Role, Status: r.Status, DepartmentIDs: []string{}})
	}
	if len(ids) == 0 {
		return out, count, nil
	}
	var links []membershipDepartment
	if err := s.db.WithContext(ctx).Where("organization_id=? AND membership_id IN ?", org, ids).Order("department_id").Find(&links).Error; err != nil {
		return nil, 0, err
	}
	indices := map[string]int{}
	for i, m := range out {
		indices[m.ID] = i
	}
	for _, l := range links {
		index := indices[l.MembershipID]
		out[index].DepartmentIDs = append(out[index].DepartmentIDs, l.DepartmentID)
		if l.IsPrimary {
			out[index].PrimaryDepartmentID = l.DepartmentID
		}
	}
	return out, count, nil
}
func (s *Store) Departments(ctx context.Context, org string) ([]application.Department, error) {
	var rows []departmentRow
	if err := s.db.WithContext(ctx).Where("organization_id=?", org).Order("sort_order,name,id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]application.Department, 0, len(rows))
	for _, r := range rows {
		parent := ""
		if r.ParentID != nil {
			parent = *r.ParentID
		}
		out = append(out, application.Department{ID: r.ID, OrganizationID: org, ParentID: parent, Name: r.Name, SortOrder: r.SortOrder})
	}
	return out, nil
}
func (s *Store) Invitations(ctx context.Context, org string) ([]application.Invitation, error) {
	var rows []invitationRow
	if err := s.db.WithContext(ctx).Where("organization_id=? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>?", org, time.Now().UTC()).Order("created_at DESC,id").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]application.Invitation, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Invitation{ID: r.ID, OrganizationID: org, Email: r.Email, Role: r.Role, ExpiresAt: r.ExpiresAt.Unix()})
	}
	return out, nil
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
func changed(r *gorm.DB) error {
	if r.Error != nil {
		return conflict(r.Error)
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}

// RequireEmptyDeployment serializes creation and enforces one organization per deployment.
// RequireEmptyDeployment 串行化创建并保证每个部署只有一个组织。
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

// OrganizationCount reads deployment cardinality for startup validation without mutating organizations.
// OrganizationCount 读取部署的组织数量用于启动校验，不修改组织数据。
func (s *Store) OrganizationCount(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&orgRow{}).Count(&count).Error
	return count, err
}
