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

const (
	invitationTTL              = 7 * 24 * time.Hour
	maxInvitationTokenLength   = 128
	recentAuthenticationWindow = 10 * time.Minute
	defaultPageSize            = 50
	maxPageSize                = 100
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
		if err := tx.Audit.Record(ctx, AuditRecord{v.OrganizationID, v.ActorID, v.Action, v.TargetID}); err != nil {
			return err
		}
	}
	return nil
}
func loadActors(ctx context.Context, tx Transaction, org, actor, target string, mode LockMode) (domain.Membership, domain.Membership, error) {
	rows, err := tx.Memberships.LoadMembers(ctx, org, actor, target, mode)
	if err != nil {
		return domain.Membership{}, domain.Membership{}, err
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
		o, err := tx.Organizations.LoadOrganization(ctx, org, orgLock)
		if err != nil {
			return err
		}
		if topLock != NoLock {
			if err := tx.Organizations.LockTopology(ctx, org, topLock); err != nil {
				return err
			}
		}
		a, t, err := loadActors(ctx, tx, org, actor, target, ExclusiveLock)
		if err != nil {
			return err
		}
		if err := domain.OrganizationAccessPolicy(o, a, action); err != nil {
			return err
		}
		return fn(tx, o, a, t)
	}))
}
func (s *Service) read(ctx context.Context, org, actor string, action domain.Action, fn func(Transaction, domain.Organization, domain.Membership) error) error {
	if !domain.ValidID(org) || !domain.ValidID(actor) {
		return domain.ErrInvalid
	}
	return operationError(s.deps.Work.Read(ctx, func(tx Transaction) error {
		o, err := tx.Organizations.LoadOrganization(ctx, org, NoLock)
		if err != nil {
			return err
		}
		a, _, err := loadActors(ctx, tx, org, actor, "", NoLock)
		if err != nil {
			return err
		}
		if err := domain.OrganizationAccessPolicy(o, a, action); err != nil {
			return err
		}
		return fn(tx, o, a)
	}))
}
func (s *Service) Create(ctx context.Context, in CreateCommand) (returnedOrganization Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "Create")
	defer func() { finish(retErr) }()
	user, name := in.UserID, in.Name
	if !domain.ValidID(user) {
		return Organization{}, domain.ErrInvalid
	}
	p, err := s.deps.Directory.AccountProfile(ctx, user)
	if err != nil {
		return Organization{}, operationError(err)
	}
	if !p.Active || !p.EmailVerified {
		return Organization{}, domain.ErrForbidden
	}
	orgID, err := cryptoutil.NewID()
	if err != nil {
		return Organization{}, err
	}
	memberID, err := cryptoutil.NewID()
	if err != nil {
		return Organization{}, err
	}
	o, err := domain.NewOrganization(domain.OrganizationID(orgID), name, domain.MembershipID(memberID), user)
	if err != nil {
		return Organization{}, err
	}
	m, err := domain.NewMembership(domain.MembershipID(memberID), domain.OrganizationID(orgID), user, domain.RoleAdmin)
	if err != nil {
		return Organization{}, err
	}
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if err := tx.Organizations.RequireEmptyDeployment(ctx); err != nil {
			return err
		}
		profile, err := tx.Eligibility.EligibleAccount(ctx, user)
		if err != nil {
			return err
		}
		if profile.ID != user || !profile.Active || !profile.EmailVerified {
			return domain.ErrForbidden
		}
		if operationErr := tx.Organizations.InsertOrganization(ctx, o); operationErr != nil {
			return operationErr
		}
		if operationErr := tx.Memberships.InsertMembership(ctx, m); operationErr != nil {
			return operationErr
		}
		return auditEvents(ctx, tx, o.Events())
	})
	if err != nil {
		return Organization{}, operationError(err)
	}
	return Organization{ID: orgID, Name: o.Snapshot().Name, Role: domain.RoleOwner}, nil
}
func (s *Service) List(ctx context.Context, user string) (organizations []Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "List")
	defer func() { finish(retErr) }()
	out := make([]Organization, 0)
	err := s.deps.Work.Read(ctx, func(tx Transaction) error { var err error; out, err = tx.Queries.Organizations(ctx, user); return err })
	if err == nil && out == nil {
		out = make([]Organization, 0)
	}
	return out, operationError(err)
}
func (s *Service) Get(ctx context.Context, in OrganizationQuery) (returnedOrganization Organization, retErr error) {
	ctx, finish := s.startTrace(ctx, "Get")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	var out Organization
	err := s.read(ctx, org, user, domain.Read, func(_ Transaction, o domain.Organization, a domain.Membership) error {
		out = Organization{ID: org, Name: o.Snapshot().Name, Role: string(o.EffectiveRole(a))}
		return nil
	})
	return out, err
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
		if err := o.Rename(a, name); err != nil {
			return err
		}
		if err := tx.Organizations.SaveOrganization(ctx, o); err != nil {
			return err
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
		if err := o.TransferOwnership(a, &t); err != nil {
			return err
		}
		if err := tx.Memberships.SaveMembership(ctx, a); err != nil {
			return err
		}
		if err := tx.Memberships.SaveMembership(ctx, t); err != nil {
			return err
		}
		if err := tx.Organizations.SaveOrganization(ctx, o); err != nil {
			return err
		}
		return auditEvents(ctx, tx, o.Events())
	})
}
func (s *Service) Members(ctx context.Context, in MembersQuery) (members []Member, totalCount int64, retErr error) {
	ctx, finish := s.startTrace(ctx, "Members")
	defer func() { finish(retErr) }()
	user, org, offset, limit := in.UserID, in.OrganizationID, in.Offset, in.Limit
	if limit < 1 || limit > maxPageSize {
		limit = defaultPageSize
	}
	if offset < 0 {
		offset = 0
	}
	items := make([]Member, 0)
	var total int64
	var owner string
	err := s.read(ctx, org, user, domain.Read, func(tx Transaction, o domain.Organization, _ domain.Membership) error {
		owner = string(o.Snapshot().OwnerMembershipID)
		var err error
		items, total, err = tx.Queries.Members(ctx, org, offset, limit)
		return err
	})
	if err != nil {
		return nil, 0, err
	}
	ids := make([]string, 0, len(items))
	seen := map[string]bool{}
	for _, m := range items {
		if !seen[m.UserID] {
			ids = append(ids, m.UserID)
			seen[m.UserID] = true
		}
	}
	profiles, err := s.deps.Directory.AccountProfiles(ctx, ids)
	if err != nil {
		return nil, 0, operationError(err)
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
	if items == nil {
		items = make([]Member, 0)
	}
	return items, total, nil
}
func (s *Service) UpdateMember(ctx context.Context, in MemberCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "UpdateMember")
	defer func() { finish(retErr) }()
	return s.mutate(ctx, in.OrganizationID, in.ActorID, in.MembershipID, domain.ManageMembers, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		if err := t.Update(o, a, domain.Role(in.Role), domain.MembershipStatus(in.Status)); err != nil {
			return err
		}
		if err := tx.Memberships.SaveMembership(ctx, t); err != nil {
			return err
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) RemoveMember(ctx context.Context, in RemoveMemberCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "RemoveMember")
	defer func() { finish(retErr) }()
	user, org, id := in.ActorID, in.OrganizationID, in.MembershipID
	return s.mutate(ctx, org, user, id, domain.Read, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, t domain.Membership) error {
		if err := t.Remove(o, a); err != nil {
			return err
		}
		if err := tx.Memberships.SaveMembership(ctx, t); err != nil {
			return err
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) Departments(ctx context.Context, in OrganizationQuery) (departments []Department, retErr error) {
	ctx, finish := s.startTrace(ctx, "Departments")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	out := make([]Department, 0)
	err := s.read(ctx, org, user, domain.Read, func(tx Transaction, _ domain.Organization, _ domain.Membership) error {
		var err error
		out, err = tx.Queries.Departments(ctx, org)
		return err
	})
	if err == nil && out == nil {
		out = make([]Department, 0)
	}
	return out, err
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
	id, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, "", domain.ManageDepartments, SharedLock, ExclusiveLock, func(tx Transaction, _ domain.Organization, _ domain.Membership, _ domain.Membership) error {
		d, err := domain.NewDepartment(domain.DepartmentState{ID: domain.DepartmentID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), ParentID: domain.DepartmentID(in.ParentID), Name: in.Name, SortOrder: in.SortOrder}, in.ActorID)
		if err != nil {
			return err
		}
		ancestors, err := tx.Departments.Ancestors(ctx, in.OrganizationID, in.ParentID)
		if err != nil {
			return err
		}
		if err := domain.DepartmentHierarchyPolicy(d.Snapshot(), ancestors); err != nil {
			return err
		}
		if err := tx.Departments.InsertDepartment(ctx, d); err != nil {
			return err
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
		d, err := tx.Departments.LoadDepartment(ctx, in.OrganizationID, in.DepartmentID)
		if err != nil {
			return err
		}
		ancestors, err := tx.Departments.Ancestors(ctx, in.OrganizationID, in.ParentID)
		if err != nil {
			return err
		}
		if err := d.Update(in.Name, domain.DepartmentID(in.ParentID), in.SortOrder, ancestors, in.ActorID); err != nil {
			return err
		}
		if err := tx.Departments.SaveDepartment(ctx, d); err != nil {
			return err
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
		d, err := tx.Departments.LoadDepartment(ctx, org, id)
		if err != nil {
			return err
		}
		children, members, err := tx.Departments.DepartmentReferences(ctx, org, id)
		if err != nil {
			return err
		}
		if err := d.Delete(children, members, user); err != nil {
			return err
		}
		if err := tx.Departments.RemoveDepartment(ctx, org, id); err != nil {
			return err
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
			d, err := tx.Departments.LoadDepartment(ctx, in.OrganizationID, id)
			if err != nil {
				return err
			}
			states = append(states, d.Snapshot())
		}
		if err := t.AssignDepartments(o, a, states, domain.DepartmentID(in.PrimaryDepartmentID)); err != nil {
			return err
		}
		if err := tx.Memberships.SaveMembership(ctx, t); err != nil {
			return err
		}
		return auditEvents(ctx, tx, t.Events())
	})
}
func (s *Service) Invite(ctx context.Context, in InviteCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Invite")
	defer func() { finish(retErr) }()
	email, err := domain.NormalizeInvitationEmail(in.Email)
	if err != nil {
		return err
	}
	raw, err := randomToken()
	if err != nil {
		return err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expiry := now.Add(invitationTTL)
	mail, err := s.deps.EmailPreparer.Prepare(ctx, notification.EmailCommand{Template: notification.TemplateOrganizationInvite, Recipient: email, Variables: map[string]string{"action_url": s.webURL + "/accept-invitation?token=" + url.QueryEscape(raw)}, AvailableAt: now, ExpiresAt: expiry})
	if err != nil {
		return operationError(err)
	}
	return s.mutate(ctx, in.OrganizationID, in.ActorID, "", domain.ManageInvitations, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, _ domain.Membership) error {
		i, err := domain.NewInvitation(domain.InvitationState{ID: domain.InvitationID(id), OrganizationID: domain.OrganizationID(in.OrganizationID), Email: email, Role: domain.Role(in.Role), InvitedBy: a.Snapshot().ID, TokenHash: hash(raw), ExpiresAt: expiry.Unix()}, o, a, now)
		if err != nil {
			return err
		}
		if err := tx.Invitations.InsertInvitation(ctx, i); err != nil {
			return err
		}
		if err := tx.Emails.Enqueue(ctx, mail); err != nil {
			return err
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
	if in.Token == "" || len(in.Token) > maxInvitationTokenLength {
		return domain.ErrInvalid
	}
	p, err := s.deps.Directory.AccountProfile(ctx, in.UserID)
	if err != nil {
		return operationError(err)
	}
	if !p.Active || !p.EmailVerified {
		return domain.ErrForbidden
	}
	lookup, err := s.deps.Invitations.InvitationByDigest(ctx, hash(in.Token), NoLock)
	if err != nil {
		return operationError(err)
	}
	org := string(lookup.Snapshot().OrganizationID)
	newID, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	return operationError(s.deps.Work.Within(ctx, func(tx Transaction) error {
		p, err := tx.Eligibility.EligibleAccount(ctx, in.UserID)
		if err != nil {
			return err
		}
		if p.ID != in.UserID || !p.Active || !p.EmailVerified {
			return domain.ErrForbidden
		}
		if _, err := tx.Organizations.LoadOrganization(ctx, org, SharedLock); err != nil {
			return err
		}
		m, err := tx.Memberships.MemberByUser(ctx, org, in.UserID, ExclusiveLock)
		fresh := errors.Is(err, domain.ErrNotFound)
		if err != nil && !fresh {
			return err
		}
		i, err := tx.Invitations.InvitationByDigest(ctx, hash(in.Token), ExclusiveLock)
		if err != nil {
			return err
		}
		if string(i.Snapshot().OrganizationID) != org {
			return domain.ErrConflict
		}
		if fresh {
			m, err = domain.NewMembership(domain.MembershipID(newID), domain.OrganizationID(org), in.UserID, i.Snapshot().Role)
		} else {
			err = m.RestoreFromInvitation(i.Snapshot().Role)
		}
		if err != nil {
			return err
		}
		if err := i.Accept(p.Email, in.UserID, string(m.Snapshot().ID), time.Now().UTC()); err != nil {
			return err
		}
		if fresh {
			err = tx.Memberships.InsertMembership(ctx, m)
		} else {
			err = tx.Memberships.SaveMembership(ctx, m)
		}
		if err != nil {
			return err
		}
		if err := tx.Invitations.SaveInvitation(ctx, i); err != nil {
			return err
		}
		return auditEvents(ctx, tx, i.Events())
	}))
}
func (s *Service) Invitations(ctx context.Context, in OrganizationQuery) (invitations []Invitation, retErr error) {
	ctx, finish := s.startTrace(ctx, "Invitations")
	defer func() { finish(retErr) }()
	user, org := in.UserID, in.OrganizationID
	out := make([]Invitation, 0)
	err := s.read(ctx, org, user, domain.ManageInvitations, func(tx Transaction, o domain.Organization, a domain.Membership) error {
		var err error
		out, err = tx.Queries.Invitations(ctx, org)
		if err != nil {
			return err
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
	if err == nil && out == nil {
		out = make([]Invitation, 0)
	}
	return out, err
}
func (s *Service) RevokeInvitation(ctx context.Context, in RevokeInvitationCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "RevokeInvitation")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.InvitationID) {
		return domain.ErrInvalid
	}
	user, org, id := in.ActorID, in.OrganizationID, in.InvitationID
	return s.mutate(ctx, org, user, "", domain.ManageInvitations, SharedLock, NoLock, func(tx Transaction, o domain.Organization, a, _ domain.Membership) error {
		i, err := tx.Invitations.LoadInvitation(ctx, org, id, ExclusiveLock)
		if err != nil {
			return err
		}
		if err := i.Revoke(o, a, time.Now().UTC()); err != nil {
			return err
		}
		if err := tx.Invitations.SaveInvitation(ctx, i); err != nil {
			return err
		}
		return auditEvents(ctx, tx, i.Events())
	})
}
func recentAuthentication(auth int64, now time.Time) bool {
	return auth > 0 && auth <= now.Unix() && now.Sub(time.Unix(auth, 0)) <= recentAuthenticationWindow
}
func randomToken() (string, error) {
	var b [32]byte
	_, err := rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), err
}
func hash(raw string) string { b := sha256.Sum256([]byte(raw)); return hex.EncodeToString(b[:]) }
func operationError(err error) error {
	if err == nil {
		return nil
	}
	for _, safe := range []error{domain.ErrInvalid, domain.ErrConflict, domain.ErrForbidden, domain.ErrNotFound, domain.ErrReauthenticationRequired, domain.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, safe) {
			return err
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
