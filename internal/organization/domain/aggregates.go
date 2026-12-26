package domain

import (
	"encoding/hex"
	"strings"
)

type OrganizationID string
type MembershipID string
type Role string
type MembershipStatus string

const (
	Active    MembershipStatus = "active"
	Suspended MembershipStatus = "suspended"
	Removed   MembershipStatus = "removed"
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
	if err := ValidateSiteName(v.Name); err != nil {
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

// EffectiveRole requires an active membership and derives ownership from the site's owner reference.
// EffectiveRole 要求成员处于活跃状态，并根据站点的所有者引用判定站主。
func (o Organization) EffectiveRole(m Membership) (Role, error) {
	if m.state.OrganizationID != o.state.ID || m.state.Status != Active {
		return "", ErrForbidden
	}
	if m.state.ID == o.state.OwnerMembershipID {
		return RoleOwner, nil
	}
	return m.state.Role, nil
}

type MembershipState struct {
	ID             MembershipID
	OrganizationID OrganizationID
	UserID         string
	Role           Role
	Status         MembershipStatus
	Version        int64
}
type Membership struct{ state MembershipState }

func RestoreMembership(v MembershipState) (Membership, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.OrganizationID)) || !ValidID(v.UserID) || !validRole(v.Role) || v.Version < 1 || (v.Status != Active && v.Status != Suspended && v.Status != Removed) {
		return Membership{}, ErrInvalid
	}
	return Membership{state: v}, nil
}
func NewMembership(id MembershipID, org OrganizationID, user string, role Role) (Membership, error) {
	return RestoreMembership(MembershipState{ID: id, OrganizationID: org, UserID: user, Role: role, Status: Active, Version: 1})
}
func (m Membership) Snapshot() MembershipState { return m.state }
