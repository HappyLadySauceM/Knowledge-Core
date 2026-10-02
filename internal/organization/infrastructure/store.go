package infrastructure

import (
	"context"
	"errors"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/audit"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type orgRow struct {
	ID                string `gorm:"primaryKey;type:uuid"`
	Name              string
	OwnerMembershipID *string `gorm:"type:uuid"`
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
	CreatedAt      time.Time
}

func (invitationRow) TableName() string { return "organization_invitations" }

type outboxRow struct {
	ID          string `gorm:"primaryKey;type:uuid"`
	Recipient   string
	Subject     string
	Ciphertext  string
	State       string
	Attempts    int
	AvailableAt time.Time
	LockedUntil *time.Time
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

func (outboxRow) TableName() string { return "email_outbox" }

type auditRow struct {
	ID             string  `gorm:"primaryKey;type:uuid"`
	OrganizationID *string `gorm:"type:uuid"`
	ActorUserID    *string `gorm:"type:uuid"`
	Action         string
	TargetID       string
	Result         string
	RequestID      string
	CreatedAt      time.Time
}

func (auditRow) TableName() string { return "audit_events" }

func (s *Store) CreateOrganization(ctx context.Context, userID, name string) (application.Organization, error) {
	var result application.Organization
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		orgID, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		memberID, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		o := orgRow{ID: orgID, Name: name, CreatedAt: now, UpdatedAt: now}
		if e := tx.Create(&o).Error; e != nil {
			return e
		}
		m := memberRow{ID: memberID, OrganizationID: o.ID, UserID: userID, Role: domain.RoleOwner, Status: "active", CreatedAt: now, UpdatedAt: now}
		if e := tx.Create(&m).Error; e != nil {
			return e
		}
		if e := tx.Model(&o).Update("owner_membership_id", m.ID).Error; e != nil {
			return e
		}
		if e := recordAudit(tx, ctx, o.ID, userID, "organization.created", m.ID); e != nil {
			return e
		}
		result = application.Organization{ID: o.ID, Name: o.Name, Role: domain.RoleOwner}
		return nil
	})
	return result, err
}
func (s *Store) Organizations(ctx context.Context, userID string) ([]application.Organization, error) {
	var rows []struct {
		ID   string
		Name string
		Role string
	}
	e := s.db.WithContext(ctx).Table("organizations o").Select("o.id,o.name,m.role").Joins("JOIN memberships m ON m.organization_id=o.id").Where("m.user_id=? AND m.status='active'", userID).Order("o.name").Scan(&rows).Error
	out := make([]application.Organization, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Organization{ID: r.ID, Name: r.Name, Role: r.Role})
	}
	return out, e
}
func (s *Store) Organization(ctx context.Context, userID, orgID string) (application.Organization, error) {
	var r orgRow
	if e := s.db.WithContext(ctx).Where("id = ?", orgID).First(&r).Error; e != nil {
		return application.Organization{}, notFound(e)
	}
	role, e := s.Role(ctx, orgID, userID)
	return application.Organization{ID: r.ID, Name: r.Name, Role: role}, e
}
func (s *Store) RenameOrganization(ctx context.Context, actor, org, name string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		owner, e := lockRole(tx, actor, org)
		if e != nil || owner.Role != domain.RoleOwner || o.OwnerMembershipID == nil || owner.ID != *o.OwnerMembershipID {
			return domain.ErrForbidden
		}
		if e := tx.Model(&o).Updates(map[string]any{"name": name, "updated_at": time.Now().UTC()}).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, org, actor, "organization.renamed", org)
	})
}
func (s *Store) TransferOwnership(ctx context.Context, actor, org, targetID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id = ?", org).Error; e != nil {
			return notFound(e)
		}
		var source memberRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id = ? AND user_id = ? AND role = 'owner' AND status='active'", org, actor).First(&source).Error; e != nil {
			return domain.ErrForbidden
		}
		if o.OwnerMembershipID == nil || source.ID != *o.OwnerMembershipID {
			return domain.ErrConflict
		}
		var target memberRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND organization_id = ? AND status='active'", targetID, org).First(&target).Error; e != nil {
			return notFound(e)
		}
		if source.ID == target.ID {
			return domain.ErrConflict
		}
		now := time.Now().UTC()
		if e := tx.Model(&source).Updates(map[string]any{"role": domain.RoleAdmin, "updated_at": now}).Error; e != nil {
			return e
		}
		if e := tx.Model(&target).Updates(map[string]any{"role": domain.RoleOwner, "updated_at": now}).Error; e != nil {
			return e
		}
		if e := tx.Model(&o).Update("owner_membership_id", target.ID).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, org, actor, "organization.ownership_transferred", target.ID)
	})
}
func (s *Store) Role(ctx context.Context, org, user string) (string, error) {
	var m memberRow
	e := s.db.WithContext(ctx).Where("organization_id=? AND user_id=? AND status='active'", org, user).First(&m).Error
	if e != nil {
		return "", notFound(e)
	}
	return m.Role, nil
}
func (s *Store) MemberRole(ctx context.Context, org, id string) (string, error) {
	var m memberRow
	e := s.db.WithContext(ctx).Where("organization_id=? AND id=?", org, id).First(&m).Error
	if e != nil {
		return "", notFound(e)
	}
	return m.Role, nil
}
func (s *Store) Authorize(ctx context.Context, user, org, action string) error {
	_, e := s.Role(ctx, org, user)
	return e
}
func (s *Store) Members(ctx context.Context, actor, org string, offset, limit int) ([]application.Member, int64, error) {
	var count int64
	if e := s.db.WithContext(ctx).Model(&memberRow{}).Where("organization_id=?", org).Count(&count).Error; e != nil {
		return nil, 0, e
	}
	var rows []struct {
		memberRow
		Email       string
		DisplayName string
	}
	e := s.db.WithContext(ctx).Table("memberships m").Select("m.*,u.email,u.display_name").Joins("JOIN users u ON u.id=m.user_id").Where("m.organization_id=?", org).Order("u.display_name,m.id").Offset(offset).Limit(limit).Scan(&rows).Error
	if e != nil {
		return nil, 0, e
	}
	out := make([]application.Member, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Member{ID: r.ID, UserID: r.UserID, Email: r.Email, DisplayName: r.DisplayName, Role: r.Role, Status: r.Status})
		ids = append(ids, r.ID)
	}
	if len(ids) == 0 {
		return out, count, nil
	}
	var links []membershipDepartment
	if e := s.db.WithContext(ctx).Where("organization_id=? AND membership_id IN ?", org, ids).Find(&links).Error; e != nil {
		return nil, 0, e
	}
	byID := map[string]int{}
	for i, m := range out {
		byID[m.ID] = i
	}
	for _, l := range links {
		i := byID[l.MembershipID]
		out[i].DepartmentIDs = append(out[i].DepartmentIDs, l.DepartmentID)
		if l.IsPrimary {
			out[i].PrimaryDepartmentID = l.DepartmentID
		}
	}
	return out, count, nil
}
func (s *Store) UpdateMember(ctx context.Context, actor, org, id, role, status string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		var a, t memberRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND user_id=? AND status='active'", org, actor).First(&a).Error; e != nil {
			return domain.ErrForbidden
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND id=?", org, id).First(&t).Error; e != nil {
			return notFound(e)
		}
		if t.Status == "removed" {
			return domain.ErrConflict
		}
		if a.Role != domain.RoleOwner && !(a.Role == domain.RoleAdmin && t.Role == domain.RoleMember && role == domain.RoleMember) {
			return domain.ErrForbidden
		}
		if role == domain.RoleOwner && (o.OwnerMembershipID == nil || id != *o.OwnerMembershipID) {
			return domain.ErrConflict
		}
		if o.OwnerMembershipID != nil && id == *o.OwnerMembershipID && (role != domain.RoleOwner || status != "active") {
			return domain.ErrConflict
		}
		if status != "active" && status != "suspended" {
			return domain.ErrInvalid
		}
		if e := tx.Model(&t).Updates(map[string]any{"role": role, "status": status, "updated_at": time.Now().UTC()}).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, org, actor, "organization.membership_updated", id)
	})
}
func (s *Store) RemoveMember(ctx context.Context, actor, org, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		var a, t memberRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND user_id=? AND status='active'", org, actor).First(&a).Error; e != nil {
			return domain.ErrForbidden
		}
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND id=?", org, id).First(&t).Error; e != nil {
			return notFound(e)
		}
		if o.OwnerMembershipID != nil && t.ID == *o.OwnerMembershipID {
			return domain.ErrConflict
		}
		if a.Role != domain.RoleOwner && !(a.Role == domain.RoleAdmin && t.Role == domain.RoleMember) && a.ID != t.ID {
			return domain.ErrForbidden
		}
		if e := tx.Model(&t).Updates(map[string]any{"status": "removed", "updated_at": time.Now().UTC()}).Error; e != nil {
			return e
		}
		if e := tx.Where("organization_id=? AND membership_id=?", org, id).Delete(&membershipDepartment{}).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, org, actor, "organization.membership_removed", id)
	})
}

func (s *Store) Departments(ctx context.Context, actor, org string) ([]application.Department, error) {
	var rows []departmentRow
	e := s.db.WithContext(ctx).Where("organization_id=?", org).Order("sort_order,name").Find(&rows).Error
	out := make([]application.Department, 0, len(rows))
	for _, r := range rows {
		p := ""
		if r.ParentID != nil {
			p = *r.ParentID
		}
		out = append(out, application.Department{ID: r.ID, OrganizationID: r.OrganizationID, ParentID: p, Name: r.Name, SortOrder: r.SortOrder})
	}
	return out, e
}
func (s *Store) SaveDepartment(ctx context.Context, actor string, d application.Department) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", d.OrganizationID).Error; e != nil {
			return notFound(e)
		}
		if _, e := lockAdmin(tx, actor, d.OrganizationID); e != nil {
			return e
		}
		if d.ParentID != "" {
			var parent departmentRow
			if e := tx.First(&parent, "id=? AND organization_id=?", d.ParentID, d.OrganizationID).Error; e != nil {
				return notFound(e)
			}
			if d.ID != "" && d.ID == d.ParentID {
				return domain.ErrInvalid
			}
			if d.ID != "" {
				var loop bool
				e := tx.Raw("WITH RECURSIVE subtree(id) AS (SELECT id FROM departments WHERE id=? AND organization_id=? UNION ALL SELECT d.id FROM departments d JOIN subtree s ON d.parent_id=s.id WHERE d.organization_id=?) SELECT EXISTS(SELECT 1 FROM subtree WHERE id=?)", d.ID, d.OrganizationID, d.OrganizationID, d.ParentID).Scan(&loop).Error
				if e != nil {
					return e
				}
				if loop {
					return domain.ErrInvalid
				}
			}
		}
		now := time.Now().UTC()
		var p *string
		if d.ParentID != "" {
			p = &d.ParentID
		}
		if d.ID == "" {
			departmentID, e := cryptoutil.NewID()
			if e != nil {
				return e
			}
			r := departmentRow{ID: departmentID, OrganizationID: d.OrganizationID, ParentID: p, Name: d.Name, SortOrder: d.SortOrder, CreatedAt: now, UpdatedAt: now}
			if e := tx.Create(&r).Error; e != nil {
				return e
			}
			return recordAudit(tx, ctx, d.OrganizationID, actor, "organization.department_created", departmentID)
		}
		result := tx.Model(&departmentRow{}).Where("id=? AND organization_id=?", d.ID, d.OrganizationID).Updates(map[string]any{"parent_id": p, "name": d.Name, "sort_order": d.SortOrder, "updated_at": now})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(tx, ctx, d.OrganizationID, actor, "organization.department_updated", d.ID)
	})
}
func (s *Store) DeleteDepartment(ctx context.Context, actor, org, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		if _, e := lockAdmin(tx, actor, org); e != nil {
			return e
		}
		var count int64
		if e := tx.Model(&departmentRow{}).Where("organization_id=? AND parent_id=?", org, id).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return domain.ErrConflict
		}
		if e := tx.Model(&membershipDepartment{}).Where("organization_id=? AND department_id=?", org, id).Count(&count).Error; e != nil {
			return e
		}
		if count > 0 {
			return domain.ErrConflict
		}
		r := tx.Where("organization_id=? AND id=?", org, id).Delete(&departmentRow{})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(tx, ctx, org, actor, "organization.department_deleted", id)
	})
}
func (s *Store) SetMemberDepartments(ctx context.Context, actor, org, id string, departments []string, primary string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		if _, e := lockAdmin(tx, actor, org); e != nil {
			return e
		}
		var m memberRow
		if e := tx.First(&m, "id=? AND organization_id=? AND status='active'", id, org).Error; e != nil {
			return notFound(e)
		}
		if (len(departments) == 0 && primary != "") || (len(departments) > 0 && primary == "") {
			return domain.ErrInvalid
		}
		if primary != "" {
			found := false
			for _, d := range departments {
				if d == primary {
					found = true
				}
			}
			if !found {
				return domain.ErrInvalid
			}
		}
		if len(departments) > 0 {
			var n int64
			if e := tx.Model(&departmentRow{}).Where("organization_id=? AND id IN ?", org, departments).Count(&n).Error; e != nil {
				return e
			}
			if int(n) != len(departments) {
				return domain.ErrInvalid
			}
		}
		if e := tx.Where("organization_id=? AND membership_id=?", org, id).Delete(&membershipDepartment{}).Error; e != nil {
			return e
		}
		for _, dep := range departments {
			r := membershipDepartment{OrganizationID: org, MembershipID: id, DepartmentID: dep, IsPrimary: dep == primary}
			if e := tx.Create(&r).Error; e != nil {
				return e
			}
		}
		return recordAudit(tx, ctx, org, actor, "organization.member_departments_changed", id)
	})
}

func (s *Store) Invite(ctx context.Context, actorID string, i application.Invitation, m application.Mail) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", i.OrganizationID).Error; e != nil {
			return notFound(e)
		}
		actor, e := lockAdmin(tx, actorID, i.OrganizationID)
		if e != nil {
			return e
		}
		if i.Role == domain.RoleAdmin && actor.Role != domain.RoleOwner {
			return domain.ErrForbidden
		}
		r := invitationRow{ID: i.ID, OrganizationID: i.OrganizationID, Email: i.Email, Role: i.Role, InvitedBy: actor.ID, TokenHash: i.TokenHash, ExpiresAt: time.Unix(i.ExpiresAt, 0).UTC(), CreatedAt: time.Now().UTC()}
		if e := tx.Create(&r).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return domain.ErrConflict
			}
			return e
		}
		mail := outboxRow{ID: m.ID, Recipient: m.Recipient, Subject: m.Subject, Ciphertext: m.Ciphertext, State: "pending", AvailableAt: time.Unix(m.AvailableAt, 0).UTC(), ExpiresAt: time.Unix(m.ExpiresAt, 0).UTC(), CreatedAt: time.Now().UTC()}
		if e := tx.Create(&mail).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, i.OrganizationID, actorID, "organization.invitation_created", i.ID)
	})
}
func (s *Store) AcceptInvitation(ctx context.Context, user, email, hash string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var t invitationRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash=? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>? AND lower(email)=?", hash, now, email).First(&t).Error; e != nil {
			return domain.ErrNotFound
		}
		var u struct {
			ID              string
			EmailVerifiedAt *time.Time
		}
		if e := tx.Table("users").Select("id,email_verified_at").Where("id=? AND lower(normalized_email)=? AND status='active'", user, email).First(&u).Error; e != nil || u.EmailVerifiedAt == nil {
			return domain.ErrForbidden
		}
		var m memberRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND user_id=?", t.OrganizationID, user).First(&m).Error; e == nil {
			if m.Status != "removed" {
				return domain.ErrConflict
			}
			if e := tx.Model(&m).Updates(map[string]any{"role": t.Role, "status": "active", "updated_at": now}).Error; e != nil {
				return e
			}
		} else if errors.Is(e, gorm.ErrRecordNotFound) {
			membershipID, e := cryptoutil.NewID()
			if e != nil {
				return e
			}
			m = memberRow{ID: membershipID, OrganizationID: t.OrganizationID, UserID: user, Role: t.Role, Status: "active", CreatedAt: now, UpdatedAt: now}
			if e := tx.Create(&m).Error; e != nil {
				if errors.Is(e, gorm.ErrDuplicatedKey) {
					return domain.ErrConflict
				}
				return e
			}
		} else {
			return e
		}
		if e := tx.Model(&t).Update("accepted_at", now).Error; e != nil {
			return e
		}
		return recordAudit(tx, ctx, t.OrganizationID, user, "organization.invitation_accepted", m.ID)
	})
}
func (s *Store) ListInvitations(ctx context.Context, actor, org string) ([]application.Invitation, error) {
	var rows []invitationRow
	e := s.db.WithContext(ctx).Where("organization_id=? AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>?", org, time.Now().UTC()).Order("created_at DESC").Find(&rows).Error
	out := make([]application.Invitation, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Invitation{ID: r.ID, OrganizationID: r.OrganizationID, Email: r.Email, Role: r.Role, ExpiresAt: r.ExpiresAt.Unix()})
	}
	return out, e
}
func (s *Store) RevokeInvitation(ctx context.Context, actor, org, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o orgRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, "id=?", org).Error; e != nil {
			return notFound(e)
		}
		if _, e := lockAdmin(tx, actor, org); e != nil {
			return e
		}
		result := tx.Model(&invitationRow{}).Where("id=? AND organization_id=? AND accepted_at IS NULL AND revoked_at IS NULL", id, org).Update("revoked_at", time.Now().UTC())
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domain.ErrNotFound
		}
		return recordAudit(tx, ctx, org, actor, "organization.invitation_revoked", id)
	})
}

func lockRole(tx *gorm.DB, userID, orgID string) (memberRow, error) {
	var m memberRow
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND user_id=? AND status='active'", orgID, userID).First(&m).Error; e != nil {
		return memberRow{}, domain.ErrForbidden
	}
	return m, nil
}

func recordAudit(tx *gorm.DB, ctx context.Context, orgID, actorID, action, targetID string) error {
	id, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	return tx.Create(&auditRow{
		ID: id, OrganizationID: &orgID, ActorUserID: &actorID, Action: action,
		TargetID: targetID, Result: "success", RequestID: audit.RequestID(ctx), CreatedAt: time.Now().UTC(),
	}).Error
}
func lockAdmin(tx *gorm.DB, userID, orgID string) (memberRow, error) {
	var m memberRow
	if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("organization_id=? AND user_id=? AND status='active'", orgID, userID).First(&m).Error; e != nil {
		return memberRow{}, domain.ErrForbidden
	}
	if m.Role != domain.RoleOwner && m.Role != domain.RoleAdmin {
		return memberRow{}, domain.ErrForbidden
	}
	return m, nil
}

func notFound(e error) error {
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return e
}
