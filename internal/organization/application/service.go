package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"

	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
)

type Service struct {
	repo          Repository
	emailPreparer notification.EmailPreparer
	webURL        string
}

// New creates an organization application service with its repository and notification composer.
// New 使用组织仓储和通知内容生成器创建组织应用服务。
func New(repo Repository, emailPreparer notification.EmailPreparer, webURL string) (*Service, error) {
	if repo == nil || emailPreparer == nil || strings.TrimSpace(webURL) == "" {
		return nil, errors.New("organization service dependencies are required")
	}
	return &Service{repo: repo, emailPreparer: emailPreparer, webURL: strings.TrimRight(webURL, "/")}, nil
}

func (s *Service) Create(ctx context.Context, userID, name string) (Organization, error) {
	name = strings.TrimSpace(name)
	if e := domain.ValidateDepartment(name); e != nil {
		return Organization{}, domain.ErrInvalid
	}
	return s.repo.CreateOrganization(ctx, userID, name)
}
func (s *Service) List(ctx context.Context, userID string) ([]Organization, error) {
	return s.repo.Organizations(ctx, userID)
}
func (s *Service) Get(ctx context.Context, userID, orgID string) (Organization, error) {
	if e := s.repo.Authorize(ctx, userID, orgID, "read"); e != nil {
		return Organization{}, e
	}
	return s.repo.Organization(ctx, userID, orgID)
}
func (s *Service) Rename(ctx context.Context, userID, orgID, name string) error {
	if e := domain.ValidateDepartment(name); e != nil {
		return e
	}
	if e := s.require(ctx, userID, orgID, domain.RoleOwner); e != nil {
		return e
	}
	return s.repo.RenameOrganization(ctx, userID, orgID, strings.TrimSpace(name))
}
func (s *Service) Transfer(ctx context.Context, userID, orgID, membershipID string, authTime int64) error {
	if !recentAuthentication(authTime, time.Now().UTC()) {
		return domain.ErrReauthenticationRequired
	}
	if e := s.require(ctx, userID, orgID, domain.RoleOwner); e != nil {
		return e
	}
	return s.repo.TransferOwnership(ctx, userID, orgID, membershipID)
}
func (s *Service) Members(ctx context.Context, userID, orgID string, offset, limit int) ([]Member, int64, error) {
	if e := s.repo.Authorize(ctx, userID, orgID, "read"); e != nil {
		return nil, 0, e
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	return s.repo.Members(ctx, userID, orgID, offset, limit)
}
func (s *Service) UpdateMember(ctx context.Context, actorID, orgID, memberID, role, status string) error {
	actor, e := s.repo.Role(ctx, orgID, actorID)
	if e != nil {
		return e
	}
	target, e := s.repo.MemberRole(ctx, orgID, memberID)
	if e != nil {
		return e
	}
	if e = domain.CanManageMember(actor, target, role); e != nil {
		return e
	}
	return s.repo.UpdateMember(ctx, actorID, orgID, memberID, role, status)
}
func (s *Service) RemoveMember(ctx context.Context, actorID, orgID, memberID string) error {
	actor, e := s.repo.Role(ctx, orgID, actorID)
	if e != nil {
		return e
	}
	target, e := s.repo.MemberRole(ctx, orgID, memberID)
	if e != nil {
		return e
	}
	if actor != domain.RoleOwner && !(actor == domain.RoleAdmin && target == domain.RoleMember) && actorID != memberID {
		return domain.ErrForbidden
	}
	if actorID == memberID && target == domain.RoleOwner {
		return domain.ErrConflict
	}
	return s.repo.RemoveMember(ctx, actorID, orgID, memberID)
}
func (s *Service) Departments(ctx context.Context, userID, orgID string) ([]Department, error) {
	if e := s.repo.Authorize(ctx, userID, orgID, "read"); e != nil {
		return nil, e
	}
	return s.repo.Departments(ctx, userID, orgID)
}
func (s *Service) SaveDepartment(ctx context.Context, userID string, d Department) error {
	if e := domain.ValidateDepartment(d.Name); e != nil {
		return e
	}
	if e := s.requireManage(ctx, userID, d.OrganizationID); e != nil {
		return e
	}
	d.Name = strings.TrimSpace(d.Name)
	return s.repo.SaveDepartment(ctx, userID, d)
}
func (s *Service) DeleteDepartment(ctx context.Context, userID, orgID, id string) error {
	if e := s.requireManage(ctx, userID, orgID); e != nil {
		return e
	}
	return s.repo.DeleteDepartment(ctx, userID, orgID, id)
}
func (s *Service) SetMemberDepartments(ctx context.Context, userID, orgID, memberID string, departments []string, primary string) error {
	if e := s.requireManage(ctx, userID, orgID); e != nil {
		return e
	}
	if (len(departments) == 0 && primary != "") || (len(departments) > 0 && primary == "") {
		return domain.ErrInvalid
	}
	seen := make(map[string]struct{}, len(departments))
	for _, id := range departments {
		if strings.TrimSpace(id) == "" {
			return domain.ErrInvalid
		}
		if _, exists := seen[id]; exists {
			return domain.ErrInvalid
		}
		seen[id] = struct{}{}
	}
	return s.repo.SetMemberDepartments(ctx, userID, orgID, memberID, departments, primary)
}
func (s *Service) Invite(ctx context.Context, userID, orgID, email, role string) error {
	email, e := normalizeEmail(email)
	if e != nil {
		return domain.ErrInvalid
	}
	actor, e := s.repo.Role(ctx, orgID, userID)
	if e != nil {
		return e
	}
	if role == domain.RoleOwner {
		return domain.ErrInvalid
	}
	if actor != domain.RoleOwner && !(actor == domain.RoleAdmin && role == domain.RoleMember) {
		return domain.ErrForbidden
	}
	if role != domain.RoleAdmin && role != domain.RoleMember {
		return domain.ErrInvalid
	}
	token, e := randomToken()
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	expires := now.Add(7 * 24 * time.Hour)
	link := s.webURL + "/accept-invitation?token=" + url.QueryEscape(token)
	invitationID, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	mail, e := s.emailPreparer.Prepare(ctx, notification.EmailCommand{Template: notification.TemplateOrganizationInvite, Recipient: email, Variables: map[string]string{"action_url": link}, AvailableAt: now, ExpiresAt: expires})
	if e != nil {
		return e
	}
	return s.repo.Invite(ctx, userID, Invitation{ID: invitationID, OrganizationID: orgID, Email: email, Role: role, TokenHash: hash(token), ExpiresAt: expires.Unix()}, mail)
}
func (s *Service) Accept(ctx context.Context, userID, email, token string) error {
	normalized, e := normalizeEmail(email)
	if e != nil || normalized == "" {
		return domain.ErrInvalid
	}
	return s.repo.AcceptInvitation(ctx, userID, normalized, hash(token))
}
func (s *Service) Invitations(ctx context.Context, userID, orgID string) ([]Invitation, error) {
	if e := s.requireManage(ctx, userID, orgID); e != nil {
		return nil, e
	}
	return s.repo.ListInvitations(ctx, userID, orgID)
}
func (s *Service) RevokeInvitation(ctx context.Context, userID, orgID, id string) error {
	if e := s.requireManage(ctx, userID, orgID); e != nil {
		return e
	}
	return s.repo.RevokeInvitation(ctx, userID, orgID, id)
}
func (s *Service) require(ctx context.Context, userID, orgID, role string) error {
	current, e := s.repo.Role(ctx, orgID, userID)
	if e != nil {
		return e
	}
	if current != role {
		return domain.ErrForbidden
	}
	return nil
}
func (s *Service) requireManage(ctx context.Context, userID, orgID string) error {
	role, e := s.repo.Role(ctx, orgID, userID)
	if e != nil {
		return e
	}
	if role != domain.RoleOwner && role != domain.RoleAdmin {
		return domain.ErrForbidden
	}
	return nil
}

func recentAuthentication(authTime int64, now time.Time) bool {
	at := time.Unix(authTime, 0)
	return authTime > 0 && !at.After(now) && now.Sub(at) <= 10*time.Minute
}

func normalizeEmail(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if len(v) > 254 || strings.ContainsAny(v, "\r\n\t ") {
		return "", domain.ErrInvalid
	}
	if strings.Count(v, "@") != 1 {
		return "", domain.ErrInvalid
	}
	parsed, err := mail.ParseAddress(v)
	if err != nil || parsed.Address != v || !strings.Contains(strings.SplitN(v, "@", 2)[1], ".") {
		return "", domain.ErrInvalid
	}
	return v, nil
}
func randomToken() (string, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
func hash(v string) string { s := sha256.Sum256([]byte(v)); return hex.EncodeToString(s[:]) }
