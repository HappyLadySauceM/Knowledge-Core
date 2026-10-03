package domain

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func identifier(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }
func organizationFixture(t *testing.T) (Organization, Membership, Membership, Membership) {
	t.Helper()
	o, e := RestoreOrganization(OrganizationState{ID: OrganizationID(identifier(1)), Name: "Example", OwnerMembershipID: MembershipID(identifier(2)), Version: 1})
	if e != nil {
		t.Fatal(e)
	}
	makeMember := func(n int, role Role) Membership {
		m, e := NewMembership(MembershipID(identifier(n)), o.state.ID, identifier(n+100), role)
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	return o, makeMember(2, RoleAdmin), makeMember(3, RoleAdmin), makeMember(4, RoleMember)
}

// TestPermissionMatrix covers every fixed action, inactive actors and cross-organization targets.
// TestPermissionMatrix 覆盖固定动作全集、非活跃操作者及跨组织目标。
func TestPermissionMatrix(t *testing.T) {
	o, owner, admin, member := organizationFixture(t)
	actions := []Action{Read, Rename, Transfer, ManageMembers, ManageDepartments, ManageInvitations, "unknown"}
	for _, a := range []Membership{owner, admin, member} {
		for _, action := range actions {
			role := o.EffectiveRole(a)
			want := action == Read || ((action == Rename || action == Transfer) && role == RoleOwner) || ((action == ManageMembers || action == ManageDepartments || action == ManageInvitations) && (role == RoleOwner || role == RoleAdmin))
			if got := OrganizationAccessPolicy(o, a, action) == nil; got != want {
				t.Fatalf("%s %s allowed=%v", role, action, got)
			}
			v := a.Snapshot()
			v.Status = Suspended
			suspended, _ := RestoreMembership(v)
			if OrganizationAccessPolicy(o, suspended, action) == nil {
				t.Fatal("suspended actor admitted")
			}
			v.Status = Removed
			removed, _ := RestoreMembership(v)
			if OrganizationAccessPolicy(o, removed, action) == nil {
				t.Fatal("removed actor admitted")
			}
		}
	}
	for _, actor := range []Membership{owner, admin, member} {
		for _, target := range []Membership{owner, admin, member} {
			for _, role := range []Role{RoleAdmin, RoleMember} {
				copy := target
				want := target.state.ID != owner.state.ID && (actor.state.ID == owner.state.ID || (actor.state.Role == RoleAdmin && target.state.Role == RoleMember && role == RoleMember))
				if got := copy.Update(o, actor, role, Active) == nil; got != want {
					t.Fatalf("update actor=%s target=%s next=%s allowed=%v", o.EffectiveRole(actor), o.EffectiveRole(target), role, got)
				}
			}
		}
	}
	for _, actor := range []Membership{owner, admin, member} {
		for _, target := range []Membership{owner, admin, member} {
			copy := target
			want := target.state.ID != owner.state.ID && (actor.state.ID == target.state.ID || actor.state.ID == owner.state.ID || (actor.state.Role == RoleAdmin && target.state.Role == RoleMember))
			if got := copy.Remove(o, actor) == nil; got != want {
				t.Fatal("remove matrix mismatch")
			}
		}
	}
	v := member.Snapshot()
	v.OrganizationID = OrganizationID(identifier(50))
	foreign, _ := RestoreMembership(v)
	if OrganizationAccessPolicy(o, foreign, Read) == nil || foreign.Update(o, owner, RoleMember, Active) == nil || foreign.Remove(o, owner) == nil {
		t.Fatal("cross-organization access allowed")
	}
	for _, actor := range []Membership{owner, admin, member} {
		for _, target := range []Membership{owner, admin, member} {
			copy := target
			want := actor.state.ID == owner.state.ID || (actor.state.Role == RoleAdmin && target.state.Role == RoleMember)
			if got := copy.AssignDepartments(o, actor, nil, "") == nil; got != want {
				t.Fatal("department assignment target protection mismatch")
			}
		}
	}
}

func TestAssignmentsAndDepartmentHierarchy(t *testing.T) {
	o, owner, _, member := organizationFixture(t)
	a := DepartmentState{ID: DepartmentID(identifier(10)), OrganizationID: o.state.ID, Name: "A", Version: 1}
	b := a
	b.ID = DepartmentID(identifier(11))
	b.ParentID = a.ID
	if member.AssignDepartments(o, owner, []DepartmentState{a, b}, a.ID) != nil {
		t.Fatal("valid assignments rejected")
	}
	v := member.Snapshot()
	v.DepartmentIDs[0] = DepartmentID(identifier(99))
	if member.Snapshot().DepartmentIDs[0] != a.ID {
		t.Fatal("snapshot leaked mutable slice")
	}
	if member.AssignDepartments(o, owner, []DepartmentState{a, b}, "") == nil || member.AssignDepartments(o, owner, []DepartmentState{a, a}, a.ID) == nil {
		t.Fatal("invalid primary/duplicate accepted")
	}
	foreign := a
	foreign.OrganizationID = OrganizationID(identifier(50))
	if member.AssignDepartments(o, owner, []DepartmentState{foreign}, a.ID) == nil {
		t.Fatal("foreign department assigned")
	}
	a.ParentID = b.ID
	if DepartmentHierarchyPolicy(a, []DepartmentState{b, a}) == nil {
		t.Fatal("cycle accepted")
	}
	if DepartmentHierarchyPolicy(b, nil) == nil || DepartmentHierarchyPolicy(b, []DepartmentState{foreign}) == nil {
		t.Fatal("incomplete or foreign chain accepted")
	}
	a.ParentID = ""
	if DepartmentHierarchyPolicy(b, []DepartmentState{a}) != nil {
		t.Fatal("valid chain rejected")
	}
	d, e := RestoreDepartment(a)
	if e != nil {
		t.Fatal(e)
	}
	if d.Delete(true, false, owner.state.UserID) == nil || d.Delete(false, true, owner.state.UserID) == nil {
		t.Fatal("referenced department deleted")
	}
}

func TestInvitationAuthorityExpiryAndConsumption(t *testing.T) {
	o, owner, admin, _ := organizationFixture(t)
	now := time.Now()
	v := InvitationState{ID: InvitationID(identifier(20)), OrganizationID: o.state.ID, Email: "invited@example.com", Role: RoleAdmin, TokenHash: strings.Repeat("a", 64), InvitedBy: admin.state.ID, ExpiresAt: now.Add(time.Hour).Unix()}
	if _, e := NewInvitation(v, o, admin, now); e == nil {
		t.Fatal("admin granted admin invitation")
	}
	v.InvitedBy = owner.state.ID
	i, e := NewInvitation(v, o, owner, now)
	if e != nil {
		t.Fatal(e)
	}
	if i.Accept("wrong@example.com", identifier(90), identifier(91), now) == nil {
		t.Fatal("wrong mailbox accepted")
	}
	if i.Accept(v.Email, identifier(90), identifier(91), now.Add(time.Hour)) == nil {
		t.Fatal("expired invitation accepted")
	}
	if e := i.Accept(v.Email, identifier(90), identifier(91), now); e != nil {
		t.Fatal(e)
	}
	if i.Accept(v.Email, identifier(90), identifier(91), now) == nil || i.Revoke(o, owner, now) == nil {
		t.Fatal("consumed invitation reused")
	}
}
