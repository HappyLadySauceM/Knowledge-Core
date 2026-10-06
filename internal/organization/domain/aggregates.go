package domain

import (
	"encoding/hex"
	"math"
	"net/mail"
	"strings"
	"time"
)

type OrganizationID string
type MembershipID string
type DepartmentID string
type InvitationID string
type Role string
type MembershipStatus string
type Action string

const (
	Active            MembershipStatus = "active"
	Suspended         MembershipStatus = "suspended"
	Removed           MembershipStatus = "removed"
	Read              Action           = "read"
	Rename            Action           = "rename"
	Transfer          Action           = "transfer"
	ManageMembers     Action           = "manage-members"
	ManageDepartments Action           = "manage-departments"
	ManageInvitations Action           = "manage-invitations"
)

// ValidID rejects malformed and empty identifiers before persistence queries.
// ValidID 在持久化查询之前拒绝畸形或空标识符。
func ValidID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	b, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	return err == nil && len(b) == 16 && id != "00000000-0000-0000-0000-000000000000"
}
func validRole(role Role) bool { return role == RoleAdmin || role == RoleMember }

func NormalizeInvitationEmail(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 254 || strings.ContainsAny(value, "\r\n\t ") || strings.Count(value, "@") != 1 {
		return "", ErrInvalid
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value || !strings.Contains(strings.SplitN(value, "@", 2)[1], ".") {
		return "", ErrInvalid
	}
	return value, nil
}

// Event is a business fact consumed by the transactional audit handler.
// Event 是由事务审计处理器消费的业务事实。
type Event struct{ OrganizationID, ActorID, Action, TargetID string }
type changes struct{ events []Event }

func (c *changes) emit(org, actor, action, target string) {
	c.events = append(c.events, Event{org, actor, action, target})
}
func (c changes) Events() []Event { return append([]Event{}, c.events...) }

type OrganizationState struct {
	ID                OrganizationID
	Name              string
	OwnerMembershipID MembershipID
	Version           int64
}
type Organization struct {
	state OrganizationState
	changes
}

// RestoreOrganization validates local structure; the transaction loads the owner membership for relational checks.
// RestoreOrganization 校验本地结构；事务加载所有者成员以校验关联事实。
func RestoreOrganization(v OrganizationState) (Organization, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.OwnerMembershipID)) || v.Version < 1 {
		return Organization{}, ErrInvalid
	}
	if err := ValidateDepartment(v.Name); err != nil {
		return Organization{}, err
	}
	return Organization{state: v}, nil
}
func NewOrganization(id OrganizationID, name string, owner MembershipID, actor string) (Organization, error) {
	o, err := RestoreOrganization(OrganizationState{id, strings.TrimSpace(name), owner, 1})
	if err == nil {
		o.emit(string(id), actor, "organization.created", string(owner))
	}
	return o, err
}
func (o Organization) Snapshot() OrganizationState { return o.state }

// EffectiveRole derives ownership from the organization's sole authoritative reference.
// EffectiveRole 根据组织唯一权威引用派生所有者角色。
func (o Organization) EffectiveRole(m Membership) Role {
	if m.state.OrganizationID != o.state.ID {
		return ""
	}
	if m.state.ID == o.state.OwnerMembershipID {
		return RoleOwner
	}
	return m.state.Role
}
func (o *Organization) Rename(actor Membership, name string) error {
	if err := OrganizationAccessPolicy(*o, actor, Rename); err != nil {
		return err
	}
	if err := ValidateDepartment(name); err != nil {
		return err
	}
	o.state.Name = strings.TrimSpace(name)
	o.emit(string(o.state.ID), actor.state.UserID, "organization.renamed", string(o.state.ID))
	return nil
}

// TransferOwnership accepts only a different active member; the application saves both members and audit atomically.
// TransferOwnership 仅接受另一个活跃成员；应用原子保存两个成员与审计。
func (o *Organization) TransferOwnership(actor Membership, target *Membership) error {
	if target == nil {
		return ErrInvalid
	}
	if err := OrganizationAccessPolicy(*o, actor, Transfer); err != nil {
		return err
	}
	if target.state.OrganizationID != o.state.ID || target.state.Status != Active || target.state.ID == o.state.OwnerMembershipID {
		return ErrConflict
	}
	o.state.OwnerMembershipID = target.state.ID
	target.state.Role = RoleAdmin
	o.emit(string(o.state.ID), actor.state.UserID, "organization.ownership_transferred", string(target.state.ID))
	return nil
}

type MembershipState struct {
	ID                  MembershipID
	OrganizationID      OrganizationID
	UserID              string
	Role                Role
	Status              MembershipStatus
	DepartmentIDs       []DepartmentID
	PrimaryDepartmentID DepartmentID
	Version             int64
}
type Membership struct {
	state MembershipState
	changes
}

// RestoreMembership validates the base role and primary assignment and copies the department slice.
// RestoreMembership 校验基础角色与主部门，并复制部门切片。
func RestoreMembership(v MembershipState) (Membership, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.OrganizationID)) || !ValidID(v.UserID) || !validRole(v.Role) || v.Version < 1 || (v.Status != Active && v.Status != Suspended && v.Status != Removed) {
		return Membership{}, ErrInvalid
	}
	if err := checkAssignments(v.DepartmentIDs, v.PrimaryDepartmentID); err != nil {
		return Membership{}, err
	}
	v.DepartmentIDs = append([]DepartmentID{}, v.DepartmentIDs...)
	return Membership{state: v}, nil
}
func NewMembership(id MembershipID, org OrganizationID, user string, role Role) (Membership, error) {
	return RestoreMembership(MembershipState{ID: id, OrganizationID: org, UserID: user, Role: role, Status: Active, Version: 1})
}
func (m Membership) Snapshot() MembershipState {
	v := m.state
	v.DepartmentIDs = append([]DepartmentID{}, v.DepartmentIDs...)
	return v
}

// OrganizationAccessPolicy denies unknown actions and inactive or foreign actors by default.
// OrganizationAccessPolicy 默认拒绝未知动作，以及非活跃或其他组织的操作者。
func OrganizationAccessPolicy(o Organization, actor Membership, action Action) error {
	if actor.state.OrganizationID != o.state.ID || actor.state.Status != Active {
		return ErrForbidden
	}
	role := o.EffectiveRole(actor)
	switch action {
	case Read:
		return nil
	case Rename, Transfer:
		if role == RoleOwner {
			return nil
		}
	case ManageMembers, ManageDepartments, ManageInvitations:
		if role == RoleOwner || role == RoleAdmin {
			return nil
		}
	}
	return ErrForbidden
}

// Update enforces owner protection and the administrator's member-only scope before changing state.
// Update 在改变状态前执行所有者保护，以及管理员仅管理普通成员的范围限制。
func (m *Membership) Update(o Organization, actor Membership, role Role, status MembershipStatus) error {
	if err := OrganizationAccessPolicy(o, actor, ManageMembers); err != nil {
		return err
	}
	if m.state.OrganizationID != o.state.ID {
		return ErrForbidden
	}
	if m.state.ID == o.state.OwnerMembershipID {
		return ErrConflict
	}
	if m.state.Status == Removed {
		return ErrConflict
	}
	if !validRole(role) || (status != Active && status != Suspended) {
		return ErrInvalid
	}
	if o.EffectiveRole(actor) == RoleAdmin && (m.state.Role != RoleMember || role != RoleMember) {
		return ErrForbidden
	}
	m.state.Role, m.state.Status = role, status
	m.emit(string(o.state.ID), actor.state.UserID, "organization.membership_updated", string(m.state.ID))
	return nil
}

// Remove permits authorized management or self-exit, protects the owner, and clears assignments.
// Remove 允许授权管理或自行退出，保护所有者，并清空部门分配。
func (m *Membership) Remove(o Organization, actor Membership) error {
	if err := OrganizationAccessPolicy(o, actor, Read); err != nil {
		return err
	}
	if m.state.OrganizationID != o.state.ID {
		return ErrForbidden
	}
	if m.state.ID == o.state.OwnerMembershipID {
		return ErrConflict
	}
	if actor.state.ID != m.state.ID && o.EffectiveRole(actor) != RoleOwner && !(o.EffectiveRole(actor) == RoleAdmin && m.state.Role == RoleMember) {
		return ErrForbidden
	}
	if m.state.Status == Removed {
		return ErrConflict
	}
	m.state.Status = Removed
	m.state.DepartmentIDs = nil
	m.state.PrimaryDepartmentID = ""
	m.emit(string(o.state.ID), actor.state.UserID, "organization.membership_removed", string(m.state.ID))
	return nil
}
func (m *Membership) RestoreFromInvitation(role Role) error {
	if m.state.Status != Removed || !validRole(role) {
		return ErrConflict
	}
	m.state.Role, m.state.Status = role, Active
	return nil
}
func checkAssignments(ids []DepartmentID, primary DepartmentID) error {
	if len(ids) == 0 {
		if primary != "" {
			return ErrInvalid
		}
		return nil
	}
	seen := map[DepartmentID]bool{}
	for _, id := range ids {
		if !ValidID(string(id)) || seen[id] {
			return ErrInvalid
		}
		seen[id] = true
	}
	if !seen[primary] {
		return ErrInvalid
	}
	return nil
}

// AssignDepartments requires same-organization facts and exactly one selected primary when nonempty.
// AssignDepartments 要求事实来自同一组织，非空集合必须指定其中一个主部门。
func (m *Membership) AssignDepartments(o Organization, actor Membership, departments []DepartmentState, primary DepartmentID) error {
	if err := OrganizationAccessPolicy(o, actor, ManageDepartments); err != nil {
		return err
	}
	if m.state.OrganizationID != o.state.ID || m.state.Status != Active {
		return ErrConflict
	}
	if o.EffectiveRole(actor) == RoleAdmin && o.EffectiveRole(*m) != RoleMember {
		return ErrForbidden
	}
	ids := make([]DepartmentID, len(departments))
	for i, d := range departments {
		if d.OrganizationID != o.state.ID {
			return ErrInvalid
		}
		ids[i] = d.ID
	}
	if err := checkAssignments(ids, primary); err != nil {
		return err
	}
	m.state.DepartmentIDs = append([]DepartmentID{}, ids...)
	m.state.PrimaryDepartmentID = primary
	m.emit(string(o.state.ID), actor.state.UserID, "organization.member_departments_changed", string(m.state.ID))
	return nil
}

type DepartmentState struct {
	ID             DepartmentID
	OrganizationID OrganizationID
	ParentID       DepartmentID
	Name           string
	SortOrder      int
	Version        int64
}
type Department struct {
	state DepartmentState
	changes
}

func RestoreDepartment(v DepartmentState) (Department, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.OrganizationID)) || (v.ParentID != "" && !ValidID(string(v.ParentID))) || v.ID == v.ParentID || v.Version < 1 || v.SortOrder < math.MinInt32 || v.SortOrder > math.MaxInt32 {
		return Department{}, ErrInvalid
	}
	if err := ValidateDepartment(v.Name); err != nil {
		return Department{}, err
	}
	return Department{state: v}, nil
}
func NewDepartment(v DepartmentState, actor string) (Department, error) {
	v.Version = 1
	v.Name = strings.TrimSpace(v.Name)
	d, err := RestoreDepartment(v)
	if err == nil {
		d.emit(string(v.OrganizationID), actor, "organization.department_created", string(v.ID))
	}
	return d, err
}
func (d Department) Snapshot() DepartmentState { return d.state }

// DepartmentHierarchyPolicy validates a complete nearest-first ancestor chain.
// DepartmentHierarchyPolicy 校验从最近父节点开始的完整祖先链。
func DepartmentHierarchyPolicy(v DepartmentState, ancestors []DepartmentState) error {
	next := v.ParentID
	seen := map[DepartmentID]bool{v.ID: true}
	for _, a := range ancestors {
		if next == "" || a.ID != next || a.OrganizationID != v.OrganizationID || seen[a.ID] {
			return ErrInvalid
		}
		seen[a.ID] = true
		next = a.ParentID
	}
	if next != "" {
		return ErrInvalid
	}
	return nil
}
func (d *Department) Update(name string, parent DepartmentID, order int, ancestors []DepartmentState, actor string) error {
	if order < math.MinInt32 || order > math.MaxInt32 {
		return ErrInvalid
	}
	v := d.state
	v.ParentID = parent
	if err := ValidateDepartment(name); err != nil {
		return err
	}
	if err := DepartmentHierarchyPolicy(v, ancestors); err != nil {
		return err
	}
	d.state.ParentID, d.state.Name, d.state.SortOrder = parent, strings.TrimSpace(name), order
	d.emit(string(v.OrganizationID), actor, "organization.department_updated", string(v.ID))
	return nil
}
func (d *Department) Delete(hasChildren, hasMembers bool, actor string) error {
	if hasChildren || hasMembers {
		return ErrConflict
	}
	d.emit(string(d.state.OrganizationID), actor, "organization.department_deleted", string(d.state.ID))
	return nil
}

type InvitationState struct {
	ID                    InvitationID
	OrganizationID        OrganizationID
	Email                 string
	Role                  Role
	TokenHash             string
	InvitedBy             MembershipID
	ExpiresAt             int64
	AcceptedAt, RevokedAt *int64
	Version               int64
}
type Invitation struct {
	state InvitationState
	changes
}

// RestoreInvitation validates canonical mailbox, base role and mutually exclusive outcomes, copying timestamps.
// RestoreInvitation 校验规范邮箱、基础角色与互斥结果，并复制时间指针。
func RestoreInvitation(v InvitationState) (Invitation, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.OrganizationID)) || !ValidID(string(v.InvitedBy)) || !validRole(v.Role) || v.ExpiresAt <= 0 || v.Version < 1 {
		return Invitation{}, ErrInvalid
	}
	hash, err := hex.DecodeString(v.TokenHash)
	if err != nil || len(hash) != 32 {
		return Invitation{}, ErrInvalid
	}
	if email, err := NormalizeInvitationEmail(v.Email); err != nil || email != v.Email || (v.AcceptedAt != nil && v.RevokedAt != nil) {
		return Invitation{}, ErrInvalid
	}
	v = copyInvitation(v)
	return Invitation{state: v}, nil
}
func copyInvitation(v InvitationState) InvitationState {
	if v.AcceptedAt != nil {
		n := *v.AcceptedAt
		v.AcceptedAt = &n
	}
	if v.RevokedAt != nil {
		n := *v.RevokedAt
		v.RevokedAt = &n
	}
	return v
}
func NewInvitation(v InvitationState, o Organization, actor Membership, now time.Time) (Invitation, error) {
	if err := OrganizationAccessPolicy(o, actor, ManageInvitations); err != nil {
		return Invitation{}, err
	}
	if v.OrganizationID != o.state.ID || v.InvitedBy != actor.state.ID || v.ExpiresAt <= now.Unix() {
		return Invitation{}, ErrInvalid
	}
	if o.EffectiveRole(actor) == RoleAdmin && v.Role != RoleMember {
		return Invitation{}, ErrForbidden
	}
	v.Version = 1
	i, err := RestoreInvitation(v)
	if err == nil {
		i.emit(string(o.state.ID), actor.state.UserID, "organization.invitation_created", string(v.ID))
	}
	return i, err
}
func (i Invitation) Snapshot() InvitationState { return copyInvitation(i.state) }

// Accept consumes once using the authoritative verified mailbox supplied through the identity contract.
// Accept 使用身份契约提供的权威已验证邮箱执行一次消费。
func (i *Invitation) Accept(email, user, member string, now time.Time) error {
	if i.state.Email != email || i.state.ExpiresAt <= now.Unix() || i.state.AcceptedAt != nil || i.state.RevokedAt != nil {
		return ErrConflict
	}
	n := now.Unix()
	i.state.AcceptedAt = &n
	i.emit(string(i.state.OrganizationID), user, "organization.invitation_accepted", member)
	return nil
}
func (i *Invitation) Revoke(o Organization, actor Membership, now time.Time) error {
	if err := OrganizationAccessPolicy(o, actor, ManageInvitations); err != nil {
		return err
	}
	if i.state.OrganizationID != o.state.ID {
		return ErrForbidden
	}
	if o.EffectiveRole(actor) == RoleAdmin && i.state.Role != RoleMember {
		return ErrForbidden
	}
	if i.state.AcceptedAt != nil || i.state.RevokedAt != nil {
		return ErrConflict
	}
	n := now.Unix()
	i.state.RevokedAt = &n
	i.emit(string(o.state.ID), actor.state.UserID, "organization.invitation_revoked", string(i.state.ID))
	return nil
}
