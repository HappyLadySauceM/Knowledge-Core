package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

type Service struct {
	deps   Dependencies
	webURL string
}

// New requires explicit transaction, identity directory and notification contracts.
// New 要求显式事务、身份目录与通知契约。
func New(deps Dependencies, webURL string) (*Service, error) {
	if deps.Work == nil || deps.Queries == nil || deps.Invitations == nil || deps.Directory == nil || deps.EmailPreparer == nil || strings.TrimSpace(webURL) == "" {
		return nil, errors.New("organization dependencies are required")
	}
	return &Service{deps: deps, webURL: strings.TrimRight(webURL, "/")}, nil
}
func auditEvents(ctx context.Context, tx Transaction, events []domain.Event) error {
	for _, v := range events {
		if e := tx.Audit.Record(ctx, AuditRecord{v.OrganizationID, v.ActorID, v.Action, v.TargetID}); e != nil {
			return e
		}
	}
	return nil
}
func loadActors(ctx context.Context, tx Transaction, org, actor, target string, mode LockMode) (domain.Membership, domain.Membership, error) {
	rows, e := tx.Memberships.LoadMembers(ctx, org, actor, target, mode)
	if e != nil {
		return domain.Membership{}, domain.Membership{}, e
	}
	var a, t domain.Membership
	for _, m := range rows {
		v := m.Snapshot()
		if v.UserID == actor {
			a = m
		}
		if string(v.ID) == target {
			t = m
		}
	}
	if a.Snapshot().ID == "" {
		return a, t, domain.ErrForbidden
	}
	if target != "" && t.Snapshot().ID == "" {
		return a, t, domain.ErrNotFound
	}
	return a, t, nil
}

// mutate acquires organization, topology and deterministic member locks before evaluating permissions.
// mutate 在判断权限前取得组织、拓扑与确定顺序的成员锁。
func (s *Service) mutate(ctx context.Context, org, actor, target string, action domain.Action, orgLock, topLock LockMode, fn func(Transaction, domain.Organization, domain.Membership, domain.Membership) error) error {
	if !domain.ValidID(org) || !domain.ValidID(actor) || (target != "" && !domain.ValidID(target)) {
		return domain.ErrInvalid
	}
	return operationError(s.deps.Work.Within(ctx, func(tx Transaction) error {
		o, e := tx.Organizations.LoadOrganization(ctx, org, orgLock)
		if e != nil {
			return e
		}
		if topLock != NoLock {
			if e := tx.Organizations.LockTopology(ctx, org, topLock); e != nil {
				return e
			}
		}
		a, t, e := loadActors(ctx, tx, org, actor, target, ExclusiveLock)
		if e != nil {
			return e
		}
		if e := domain.OrganizationAccessPolicy(o, a, action); e != nil {
			return e
		}
		return fn(tx, o, a, t)
	}))
}
func (s *Service) read(ctx context.Context, org, actor string, action domain.Action, fn func(Transaction, domain.Organization, domain.Membership) error) error {
	if !domain.ValidID(org) || !domain.ValidID(actor) {
		return domain.ErrInvalid
	}
	return operationError(s.deps.Work.Read(ctx, func(tx Transaction) error {
		o, e := tx.Organizations.LoadOrganization(ctx, org, NoLock)
		if e != nil {
			return e
		}
		a, _, e := loadActors(ctx, tx, org, actor, "", NoLock)
		if e != nil {
			return e
		}
		if e := domain.OrganizationAccessPolicy(o, a, action); e != nil {
			return e
		}
		return fn(tx, o, a)
	}))
}
func (s *Service) Create(ctx context.Context, in CreateCommand) (ret0 Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "Create")
	defer func() { finish(retErr) }()
	user, name := in.UserID, in.Name
	if !domain.ValidID(user) {
		return Organization{}, domain.ErrInvalid
	}
	p, e := s.deps.Directory.AccountProfile(ctx, user)
	if e != nil {
		return Organization{}, operationError(e)
	}
	if !p.Active || !p.EmailVerified {
		return Organization{}, domain.ErrForbidden
	}
	orgID, e := cryptoutil.NewID()
	if e != nil {
		return Organization{}, e
	}
	memberID, e := cryptoutil.NewID()
	if e != nil {
		return Organization{}, e
	}
	o, e := domain.NewOrganization(domain.OrganizationID(orgID), name, domain.MembershipID(memberID), user)
	if e != nil {
		return Organization{}, e
	}
	m, e := domain.NewMembership(domain.MembershipID(memberID), domain.OrganizationID(orgID), user, domain.RoleAdmin)
	if e != nil {
		return Organization{}, e
	}
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		profile, err := tx.Eligibility.EligibleAccount(ctx, user)
		if err != nil {
			return err
		}
		if profile.ID != user || !profile.Active || !profile.EmailVerified {
			return domain.ErrForbidden
		}
		if e := tx.Organizations.InsertOrganization(ctx, o); e != nil {
			return e
		}
		if e := tx.Memberships.InsertMembership(ctx, m); e != nil {
			return e
		}
		return auditEvents(ctx, tx, o.Events())
	})
	if e != nil {
		return Organization{}, operationError(e)
	}
	return Organization{ID: orgID, Name: o.Snapshot().Name, Role: domain.RoleOwner}, nil
}
func (s *Service) List(ctx context.Context, user string) (ret0 []Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "List")
	defer func() { finish(retErr) }()
	var out []Organization
	e := s.deps.Work.Read(ctx, func(tx Transaction) error { var e error; out, e = tx.Queries.Organizations(ctx, user); return e })
	return out, operationError(e)
}
func (s *Service) Get(ctx context.Context, in OrganizationQuery) (ret0 Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "Get")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	var out Organization
	e := s.read(ctx, org, user, domain.Read, func(_ Transaction, o domain.Organization, a domain.Membership) error {
		out = Organization{ID: org, Name: o.Snapshot().Name, Role: string(o.EffectiveRole(a))}
		return nil
	})
	return out, e
}
func (s *Service) CheckAccess(ctx context.Context, in contracts.AccessRequest) (retErr error) {
	ctx, finish := s.startTrace(ctx, "CheckAccess")
	defer func() { finish(retErr) }()
	return s.read(ctx, in.OrganizationID, in.UserID, domain.Action(in.Action), func(Transaction, domain.Organization, domain.Membership) error { return nil })
}
func (s *Service) Rename(ctx context.Context, in RenameCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Rename")
	defer func() { finish(retErr) }()
	user, org, name := in.ActorID, in.OrganizationID, in.Name
	return s.mutate(ctx, org, user, "", domain.Rename, ExclusiveLock, NoLock, func(tx Transaction, o domain.Organization, a, _ domain.Membership) error {
		if e := o.Rename(a, name); e != nil {
			return e
		}
		if e := tx.Organizations.SaveOrganization(ctx, o); e != nil {
			return e
		}
		return auditEvents(ctx, tx, o.Events())
	})
}
func (s *Service) Transfer(ctx context.Context, in TransferCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Transfer")
	defer func() { finish(retErr) }()
	user, org, target, authTime := in.ActorID, in.OrganizationID, in.MembershipID, in.AuthTime
	if !recentAuthentication(authTime, time.Now()) {
		return domain.ErrReauthenticationRequired
	}
	return s.mutate(ctx, org, user, target, domain.Transfer, ExclusiveLock, NoLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		if e := o.TransferOwnership(a, &t); e != nil {
			return e
		}
		if e := tx.Memberships.SaveMembership(ctx, a); e != nil {
			return e
		}
		if e := tx.Memberships.SaveMembership(ctx, t); e != nil {
			return e
		}
		if e := tx.Organizations.SaveOrganization(ctx, o); e != nil {
			return e
		}
		return auditEvents(ctx, tx, o.Events())
	})
}
func (s *Service) Members(ctx context.Context, in MembersQuery) (ret0 []Member, ret1 int64, retErr error) {
	ctx, finish := s.startTrace(ctx, "Members")
	defer func() { finish(retErr) }()
	user, org, offset, limit := in.UserID, in.OrganizationID, in.Offset, in.Limit
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	var items []Member
	var total int64
	var owner string
	e := s.read(ctx, org, user, domain.Read, func(tx Transaction, o domain.Organization, _ domain.Membership) error {
		owner = string(o.Snapshot().OwnerMembershipID)
		var e error
		items, total, e = tx.Queries.Members(ctx, org, offset, limit)
		return e
	})
	if e != nil {
		return nil, 0, e
	}
	ids := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, m := range items {
		if !seen[m.UserID] {
			ids = append(ids, m.UserID)
			seen[m.UserID] = true
		}
	}
	profiles, e := s.deps.Directory.AccountProfiles(ctx, ids)
	if e != nil {
		return nil, 0, operationError(e)
	}
	for i := range items {
		p, ok := profiles[items[i].UserID]
		if !ok {
			return nil, 0, domain.ErrUnavailable
		}
		items[i].Email, items[i].DisplayName = p.Email, p.DisplayName
		if items[i].ID == owner {
			items[i].Role = domain.RoleOwner
		}
	}
	return items, total, nil
}
func (s *Service) UpdateMember(ctx context.Context, in MemberCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "UpdateMember")
	defer func() { finish(retErr) }()
	return s.mutate(ctx, in.OrganizationID, in.ActorID, in.MembershipID, domain.ManageMembers, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		if e := t.Update(o, a, domain.Role(in.Role), domain.MembershipStatus(in.Status)); e != nil {
			return e
		}
		if e := tx.Memberships.SaveMembership(ctx, t); e != nil {
			return e
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) RemoveMember(ctx context.Context, in RemoveMemberCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "RemoveMember")
	defer func() { finish(retErr) }()
	user, org, id := in.ActorID, in.OrganizationID, in.MembershipID
	return s.mutate(ctx, org, user, id, domain.Read, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		if e := t.Remove(o, a); e != nil {
			return e
		}
		if e := tx.Memberships.SaveMembership(ctx, t); e != nil {
			return e
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) Departments(ctx context.Context, in OrganizationQuery) (ret0 []Department, retErr error) {
	ctx, finish := s.startTrace(ctx, "Departments")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	var out []Department
	e := s.read(ctx, org, user, domain.Read, func(tx Transaction, _ domain.Organization, _ domain.Membership) error {
		var e error
		out, e = tx.Queries.Departments(ctx, org)
		return e
	})
	return out, e
}
func (s *Service) CreateDepartment(ctx context.Context, in DepartmentCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "CreateDepartment")
	defer func() { finish(retErr) }()
	if in.ParentID != "" && !domain.ValidID(in.ParentID) {
		return domain.ErrInvalid
	}
	if in.DepartmentID != "" {
		return domain.ErrInvalid
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, "", domain.ManageDepartments, SharedLock, ExclusiveLock, func(tx Transaction, _ domain.Organization, _ domain.Membership, _ domain.Membership) error {
		d, e := domain.NewDepartment(domain.DepartmentState{ID: domain.DepartmentID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), ParentID: domain.DepartmentID(in.ParentID), Name: in.Name, SortOrder: in.SortOrder}, in.ActorID)
		if e != nil {
			return e
		}
		ancestors, e := tx.Departments.Ancestors(ctx, in.OrganizationID, in.ParentID)
		if e != nil {
			return e
		}
		if e := domain.DepartmentHierarchyPolicy(d.Snapshot(), ancestors); e != nil {
			return e
		}
		if e := tx.Departments.InsertDepartment(ctx, d); e != nil {
			return e
		}
		return auditEvents(ctx, tx, d.Events())
	})
}
func (s *Service) UpdateDepartment(ctx context.Context, in DepartmentCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "UpdateDepartment")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.DepartmentID) || (in.ParentID != "" && !domain.ValidID(in.ParentID)) {
		return domain.ErrInvalid
	}
	if in.DepartmentID == "" {
		return domain.ErrInvalid
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, "", domain.ManageDepartments, SharedLock, ExclusiveLock, func(tx Transaction, _ domain.Organization, _ domain.Membership, _ domain.Membership) error {
		d, e := tx.Departments.LoadDepartment(ctx, in.OrganizationID, in.DepartmentID)
		if e != nil {
			return e
		}
		ancestors, e := tx.Departments.Ancestors(ctx, in.OrganizationID, in.ParentID)
		if e != nil {
			return e
		}
		if e := d.Update(in.Name, domain.DepartmentID(in.ParentID), in.SortOrder, ancestors, in.ActorID); e != nil {
			return e
		}
		if e := tx.Departments.SaveDepartment(ctx, d); e != nil {
			return e
		}
		return auditEvents(ctx, tx, d.Events())
	})
}
func (s *Service) DeleteDepartment(ctx context.Context, in DeleteDepartmentCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "DeleteDepartment")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.DepartmentID) {
		return domain.ErrInvalid
	}
	user, org, id := in.ActorID, in.OrganizationID, in.DepartmentID
	return s.mutate(ctx, org, user, "", domain.ManageDepartments, SharedLock, ExclusiveLock, func(tx Transaction, _ domain.Organization, _ domain.Membership, _ domain.Membership) error {
		d, e := tx.Departments.LoadDepartment(ctx, org, id)
		if e != nil {
			return e
		}
		children, members, e := tx.Departments.DepartmentReferences(ctx, org, id)
		if e != nil {
			return e
		}
		if e := d.Delete(children, members, user); e != nil {
			return e
		}
		if e := tx.Departments.RemoveDepartment(ctx, org, id); e != nil {
			return e
		}
		return auditEvents(ctx, tx, d.Events())
	})
}
func (s *Service) SetMemberDepartments(ctx context.Context, in AssignDepartmentsCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "SetMemberDepartments")
	defer func() { finish(retErr) }()
	for _, id := range in.DepartmentIDs {
		if !domain.ValidID(id) {
			return domain.ErrInvalid
		}
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, in.MembershipID, domain.ManageDepartments, SharedLock, SharedLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		states := make([]domain.DepartmentState, 0, len(in.DepartmentIDs))
		for _, id := range in.DepartmentIDs {
			d, e := tx.Departments.LoadDepartment(ctx, in.OrganizationID, id)
			if e != nil {
				return e
			}
			states = append(states, d.Snapshot())
		}
		if e := t.AssignDepartments(o, a, states, domain.DepartmentID(in.PrimaryDepartmentID)); e != nil {
			return e
		}
		if e := tx.Memberships.SaveMembership(ctx, t); e != nil {
			return e
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) Invite(ctx context.Context, in InviteCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Invite")
	defer func() { finish(retErr) }()
	email, e := domain.NormalizeInvitationEmail(in.Email)
	if e != nil {
		return e
	}
	raw, e := randomToken()
	if e != nil {
		return e
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	expiry := now.Add(7 * 24 * time.Hour)
	mail, e := s.deps.EmailPreparer.Prepare(ctx, notification.EmailCommand{Template: notification.TemplateOrganizationInvite, Recipient: email, Variables: map[string]string{"action_url": s.webURL + "/accept-invitation?token=" + url.QueryEscape(raw)}, AvailableAt: now, ExpiresAt: expiry})
	if e != nil {
		return operationError(e)
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, "", domain.ManageInvitations, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, _ domain.Membership) error {
		i, e := domain.NewInvitation(domain.InvitationState{ID: domain.InvitationID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), Email: email, Role: domain.Role(in.Role), InvitedBy: a.Snapshot().ID, TokenHash: hash(raw), ExpiresAt: expiry.Unix()}, o, a, now)
		if e != nil {
			return e
		}
		if e := tx.Invitations.InsertInvitation(ctx, i); e != nil {
			return e
		}
		if e := tx.Emails.Enqueue(ctx, mail); e != nil {
			return e
		}
		return auditEvents(ctx, tx, i.Events())
	})
}
func (s *Service) Accept(ctx context.Context, in AcceptCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Accept")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.UserID) {
		return domain.ErrInvalid
	}
	if in.Token == "" || len(in.Token) > 128 {
		return domain.ErrInvalid
	}
	p, e := s.deps.Directory.AccountProfile(ctx, in.UserID)
	if e != nil {
		return operationError(e)
	}
	if !p.Active || !p.EmailVerified {
		return domain.ErrForbidden
	}
	lookup, e := s.deps.Invitations.InvitationByDigest(ctx, hash(in.Token), NoLock)
	if e != nil {
		return operationError(e)
	}
	org := string(lookup.Snapshot().OrganizationID)
	newID, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	return operationError(s.deps.Work.Within(ctx, func(tx Transaction) error {
		p, e := tx.Eligibility.EligibleAccount(ctx, in.UserID)
		if e != nil {
			return e
		}
		if p.ID != in.UserID || !p.Active || !p.EmailVerified {
			return domain.ErrForbidden
		}
		if _, e := tx.Organizations.LoadOrganization(ctx, org, SharedLock); e != nil {
			return e
		}
		m, e := tx.Memberships.MemberByUser(ctx, org, in.UserID, ExclusiveLock)
		fresh := errors.Is(e, domain.ErrNotFound)
		if e != nil && !fresh {
			return e
		}
		i, e := tx.Invitations.InvitationByDigest(ctx, hash(in.Token), ExclusiveLock)
		if e != nil {
			return e
		}
		if string(i.Snapshot().OrganizationID) != org {
			return domain.ErrConflict
		}
		if fresh {
			m, e = domain.NewMembership(domain.MembershipID(newID), domain.OrganizationID(org), in.UserID, i.Snapshot().Role)
		} else {
			e = m.RestoreFromInvitation(i.Snapshot().Role)
		}
		if e != nil {
			return e
		}
		if e := i.Accept(p.Email, in.UserID, string(m.Snapshot().ID), time.Now().UTC()); e != nil {
			return e
		}
		if fresh {
			e = tx.Memberships.InsertMembership(ctx, m)
		} else {
			e = tx.Memberships.SaveMembership(ctx, m)
		}
		if e != nil {
			return e
		}
		if e := tx.Invitations.SaveInvitation(ctx, i); e != nil {
			return e
		}
		return auditEvents(ctx, tx, i.Events())
	}))
}
func (s *Service) Invitations(ctx context.Context, in OrganizationQuery) (ret0 []Invitation, retErr error) {
	ctx, finish := s.startTrace(ctx, "Invitations")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	var out []Invitation
	e := s.read(ctx, org, user, domain.ManageInvitations, func(tx Transaction, o domain.Organization, a domain.Membership) error {
		var e error
		out, e = tx.Queries.Invitations(ctx, org)
		if e != nil {
			return e
		}
		if o.EffectiveRole(a) == domain.RoleAdmin {
			filtered := make([]Invitation, 0, len(out))
			for _, invitation := range out {
				if invitation.Role == domain.RoleMember {
					filtered = append(filtered, invitation)
				}
			}
			out = filtered
		}
		return nil
	})
	return out, e
}
func (s *Service) RevokeInvitation(ctx context.Context, in RevokeInvitationCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "RevokeInvitation")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.InvitationID) {
		return domain.ErrInvalid
	}
	user, org, id := in.ActorID, in.OrganizationID, in.InvitationID
	return s.mutate(ctx, org, user, "", domain.ManageInvitations, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, _ domain.Membership) error {
		i, e := tx.Invitations.LoadInvitation(ctx, org, id, ExclusiveLock)
		if e != nil {
			return e
		}
		if e := i.Revoke(o, a, time.Now().UTC()); e != nil {
			return e
		}
		if e := tx.Invitations.SaveInvitation(ctx, i); e != nil {
			return e
		}
		return auditEvents(ctx, tx, i.Events())
	})
}
func recentAuthentication(auth int64, now time.Time) bool {
	return auth > 0 && auth <= now.Unix() && now.Sub(time.Unix(auth, 0)) <= 10*time.Minute
}
func randomToken() (string, error) {
	var b [32]byte
	_, e := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), e
}
func hash(raw string) string { b := sha256.Sum256([]byte(raw)); return hex.EncodeToString(b[:]) }
func operationError(e error) error {
	if e == nil {
		return nil
	}
	for _, safe := range []error{domain.ErrInvalid, domain.ErrConflict, domain.ErrForbidden, domain.ErrNotFound, domain.ErrReauthenticationRequired, domain.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(e, safe) {
			return e
		}
	}
	return fmt.Errorf("%w: organization dependency", domain.ErrUnavailable)
}

// startTrace keeps instrumentation optional for isolated application tests.
// startTrace 使独立应用测试可不装配观测实现。
func (s *Service) startTrace(ctx context.Context, op string) (context.Context, func(error)) {
	if s.deps.Tracer == nil {
		return ctx, func(error) {}
	}
	return s.deps.Tracer.Start(ctx, op)
}
