// Package infrastructure implements identity persistence and external adapters.
// Package infrastructure 实现身份持久化与外部适配器。
package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db    *gorm.DB
	cache ephemeral.Store
}

// NewStore binds persistence to a root connection or an explicit transaction.
// NewStore 将持久化绑定到根连接或显式事务。
func NewStore(db *gorm.DB, cache ephemeral.Store) *Store { return &Store{db: db, cache: cache} }

// LockEmail serializes registration and confirmation for the same canonical key.
// LockEmail 串行化同一规范邮箱的注册和确认。
func (s *Store) LockEmail(ctx context.Context, email string) error {
	if s.db.Dialector.Name() == "sqlite" {
		return s.db.WithContext(ctx).Exec("UPDATE users SET security_version=security_version WHERE normalized_email=?", email).Error
	}
	return s.db.WithContext(ctx).Exec("SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", email).Error
}

type userRow struct {
	ID                 string `gorm:"primaryKey;type:uuid"`
	Email              string
	Username           *string
	NormalizedEmail    string `gorm:"uniqueIndex;size:254"`
	DisplayName        string
	Status             string
	EmailVerifiedAt    *time.Time
	ReaderRegistration bool
	SecurityVersion    int64
	MustChangePassword bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (userRow) TableName() string { return "users" }

type credentialRow struct {
	UserID       string `gorm:"primaryKey;type:uuid"`
	PasswordHash string
	ChangedAt    time.Time
}

func (credentialRow) TableName() string { return "password_credentials" }

type tokenRow struct {
	Pending    string
	ID         string  `gorm:"primaryKey;type:uuid"`
	UserID     *string `gorm:"type:uuid"`
	Email      string
	Purpose    string
	TokenHash  string `gorm:"uniqueIndex"`
	ExpiresAt  time.Time
	ConsumedAt *time.Time
	CreatedAt  time.Time
}

func (tokenRow) TableName() string { return "action_tokens" }

type sessionRow struct {
	ID              string `gorm:"primaryKey;type:uuid"`
	UserID          string `gorm:"type:uuid;index"`
	TokenHash       string `gorm:"uniqueIndex"`
	SecurityVersion int64
	AuthTime        time.Time
	LastSeenAt      time.Time
	ExpiresAt       time.Time
	RevokedAt       *time.Time
	CSRFHash        string
	CreatedAt       time.Time
}

func (sessionRow) TableName() string { return "sessions" }

type identityRow struct {
	ID        string `gorm:"primaryKey;type:uuid"`
	UserID    string `gorm:"type:uuid;uniqueIndex:ux_external_identity_user_provider"`
	Provider  string `gorm:"uniqueIndex:ux_external_identity_user_provider;uniqueIndex:ux_external_identity_subject"`
	Subject   string `gorm:"uniqueIndex:ux_external_identity_subject"`
	Email     string
	CreatedAt time.Time
}

func (identityRow) TableName() string { return "external_identities" }

func (s *Store) Account(ctx context.Context, id string, lock bool) (domain.Account, error) {
	var r userRow
	q := s.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.First(&r, "id=?", id).Error; err != nil {
		return domain.Account{}, missing(err)
	}
	return s.restoreAccount(ctx, r)
}
func (s *Store) AccountByEmail(ctx context.Context, email string) (domain.Account, error) {
	var r userRow
	if err := s.db.WithContext(ctx).First(&r, "normalized_email=?", email).Error; err != nil {
		return domain.Account{}, missing(err)
	}
	return s.restoreAccount(ctx, r)
}
func (s *Store) AccountByUsername(ctx context.Context, username string) (domain.Account, error) {
	var r userRow
	if err := s.db.WithContext(ctx).First(&r, "username=?", username).Error; err != nil {
		return domain.Account{}, missing(err)
	}
	return s.restoreAccount(ctx, r)
}
func (s *Store) AccountByExternal(ctx context.Context, provider, subject string) (domain.Account, error) {
	var r identityRow
	if err := s.db.WithContext(ctx).First(&r, "provider=? AND subject=?", provider, subject).Error; err != nil {
		return domain.Account{}, missing(err)
	}
	return s.Account(ctx, r.UserID, false)
}
func (s *Store) restoreAccount(ctx context.Context, r userRow) (domain.Account, error) {
	var c credentialRow
	if err := s.db.WithContext(ctx).First(&c, "user_id=?", r.ID).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Account{}, err
	}
	var ext identityRow
	var all []identityRow
	if err := s.db.WithContext(ctx).Where("user_id=?", r.ID).Find(&all).Error; err != nil {
		return domain.Account{}, err
	}
	var others [3]domain.External
	i := 0
	for _, x := range all {
		if x.Provider == "github" {
			ext = x
		} else if i < len(others) {
			others[i] = domain.ExternalCredential(x.Provider, x.Subject, x.Email)
			i++
		}
	}
	var verified *int64
	if r.EmailVerifiedAt != nil {
		n := r.EmailVerifiedAt.Unix()
		verified = &n
	}
	var username string
	if r.Username != nil {
		username = *r.Username
	}
	return domain.RestoreAccount(domain.AccountState{ID: domain.AccountID(r.ID), Email: domain.Email(r.NormalizedEmail), Username: username, DisplayName: r.DisplayName, Status: domain.AccountStatus(r.Status), VerifiedAt: verified, ReaderRegistration: r.ReaderRegistration, SecurityVersion: r.SecurityVersion, PasswordHash: c.PasswordHash, Others: others, GitHubSubject: ext.Subject, GitHubEmail: ext.Email, MustChangePassword: r.MustChangePassword})
}
func (s *Store) InsertAccount(ctx context.Context, a domain.Account) error {
	v := a.Snapshot()
	now := time.Now().UTC()
	var verified *time.Time
	if v.VerifiedAt != nil {
		n := time.Unix(*v.VerifiedAt, 0).UTC()
		verified = &n
	}
	var username *string
	if v.Username != "" {
		username = &v.Username
	}
	r := userRow{ID: string(v.ID), Email: string(v.Email), Username: username, NormalizedEmail: string(v.Email), DisplayName: v.DisplayName, Status: string(v.Status), EmailVerifiedAt: verified, ReaderRegistration: v.ReaderRegistration, SecurityVersion: v.SecurityVersion, MustChangePassword: v.MustChangePassword, CreatedAt: now, UpdatedAt: now}
	q := s.db.WithContext(ctx)
	if v.Email == "" {
		q = q.Omit("Email", "NormalizedEmail")
	}
	if err := q.Create(&r).Error; err != nil {
		return conflict(err)
	}
	return s.saveCredentials(ctx, v, now)
}

// SaveAccount rejects stale credential writes before changing any aggregate-owned row; callers bind a transaction.
// SaveAccount 在修改聚合内部表之前拒绝陈旧凭据写入；调用方须绑定事务。
func (s *Store) SaveAccount(ctx context.Context, a domain.Account) (notificationErr error) {

	v := a.Snapshot()
	now := time.Now().UTC()
	// An empty username persists as NULL so the optional uniqueness contract stays stable.
	// 空用户名持久化为 NULL，保持可选唯一契约稳定。
	var username any
	if v.Username != "" {
		username = v.Username
	}
	updates := map[string]any{"display_name": v.DisplayName, "security_version": v.SecurityVersion, "status": v.Status, "must_change_password": v.MustChangePassword, "username": username, "updated_at": now}
	if v.Email != "" {
		updates["email"] = v.Email
		updates["normalized_email"] = v.Email
		if v.VerifiedAt == nil {
			updates["email_verified_at"] = nil
		} else {
			updates["email_verified_at"] = time.Unix(*v.VerifiedAt, 0).UTC()
		}
	}
	r := s.db.WithContext(ctx).Model(&userRow{}).Where("id=? AND security_version=?", v.ID, a.LoadedSecurityVersion()).Updates(updates)
	if r.Error != nil {
		return conflict(r.Error)
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	// Profile edits leave the credential change timestamp untouched.
	// 修改昵称不更新凭据变更时间。
	if v.SecurityVersion == a.LoadedSecurityVersion() {
		return nil
	}
	return s.saveCredentials(ctx, v, now)
}
func (s *Store) saveCredentials(ctx context.Context, v domain.AccountState, now time.Time) error {
	if v.PasswordHash != "" {
		c := credentialRow{UserID: string(v.ID), PasswordHash: v.PasswordHash, ChangedAt: now}
		if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"password_hash", "changed_at"})}).Create(&c).Error; err != nil {
			return err
		}
	}
	q := s.db.WithContext(ctx).Where("user_id=?", v.ID)
	var keep []string
	for _, x := range v.Credentials() {
		id, err := cryptoutil.NewID()
		if err != nil {
			return err
		}
		provider, subject, email := x.Values()
		r := identityRow{ID: id, UserID: string(v.ID), Provider: provider, Subject: subject, Email: email, CreatedAt: now}
		if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}, {Name: "provider"}}, DoUpdates: clause.AssignmentColumns([]string{"subject", "email"})}).Create(&r).Error; err != nil {
			return conflict(err)
		}
		keep = append(keep, provider)
	}
	if len(keep) > 0 {
		q = q.Where("provider NOT IN ?", keep)
	}
	return q.Delete(&identityRow{}).Error
}
func (s *Store) Session(ctx context.Context, id string, lock bool) (domain.Session, error) {
	var r sessionRow
	q := s.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.First(&r, "id=?", id).Error; err != nil {
		return domain.Session{}, missing(err)
	}
	return restoreSession(r)
}
func (s *Store) SessionByDigest(ctx context.Context, hash string) (domain.Session, error) {
	var r sessionRow
	if err := s.db.WithContext(ctx).First(&r, "token_hash=?", hash).Error; err != nil {
		return domain.Session{}, missing(err)
	}
	return restoreSession(r)
}
func restoreSession(r sessionRow) (domain.Session, error) {
	var revoked *int64
	if r.RevokedAt != nil {
		n := r.RevokedAt.Unix()
		revoked = &n
	}
	return domain.RestoreSession(domain.SessionState{ID: domain.SessionID(r.ID), UserID: domain.AccountID(r.UserID), TokenHash: domain.Digest(r.TokenHash), CSRFHash: domain.Digest(r.CSRFHash), SecurityVersion: r.SecurityVersion, AuthTime: r.AuthTime.Unix(), ExpiresAt: r.ExpiresAt.Unix(), LastSeenAt: r.LastSeenAt.Unix(), CreatedAt: r.CreatedAt.Unix(), RevokedAt: revoked})
}
func (s *Store) ActiveSessions(ctx context.Context, user string, now time.Time, idle time.Duration) ([]domain.Session, error) {
	var rows []sessionRow
	err := s.db.WithContext(ctx).Where("user_id=? AND revoked_at IS NULL AND expires_at>? AND last_seen_at>=? AND security_version=(SELECT security_version FROM users WHERE id=?)", user, now, now.Add(-idle), user).Order("created_at,id").Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.Session, 0, len(rows))
	for _, r := range rows {
		v, operationErr := restoreSession(r)
		if operationErr != nil {
			return nil, operationErr
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) InsertSession(ctx context.Context, session domain.Session) error {
	v := session.Snapshot()
	r := sessionRow{ID: string(v.ID), UserID: string(v.UserID), TokenHash: string(v.TokenHash), CSRFHash: string(v.CSRFHash), SecurityVersion: v.SecurityVersion, AuthTime: time.Unix(v.AuthTime, 0).UTC(), LastSeenAt: time.Unix(v.LastSeenAt, 0).UTC(), ExpiresAt: time.Unix(v.ExpiresAt, 0).UTC(), CreatedAt: time.Unix(v.CreatedAt, 0).UTC()}
	return conflict(s.db.WithContext(ctx).Create(&r).Error)
}
func (s *Store) SaveSession(ctx context.Context, session domain.Session) (notificationErr error) {

	v := session.Snapshot()
	var revoked *time.Time
	if v.RevokedAt != nil {
		n := time.Unix(*v.RevokedAt, 0).UTC()
		revoked = &n
	}
	r := s.db.WithContext(ctx).Model(&sessionRow{}).Where("id=?", v.ID).Updates(map[string]any{"last_seen_at": time.Unix(v.LastSeenAt, 0).UTC(), "csrf_hash": v.CSRFHash, "revoked_at": revoked})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrInvalidToken
	}
	return nil
}
func (s *Store) Token(ctx context.Context, hash string, lock bool) (domain.ActionToken, error) {
	var r tokenRow
	q := s.db.WithContext(ctx)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.First(&r, "token_hash=?", hash).Error; err != nil {
		return domain.ActionToken{}, missing(err)
	}
	var uid domain.AccountID
	if r.UserID != nil {
		uid = domain.AccountID(*r.UserID)
	}
	var consumed *int64
	if r.ConsumedAt != nil {
		n := r.ConsumedAt.Unix()
		consumed = &n
	}
	return domain.RestoreToken(domain.TokenState{Pending: r.Pending, ID: domain.TokenID(r.ID), UserID: uid, Email: domain.Email(r.Email), Purpose: domain.TokenPurpose(r.Purpose), Hash: domain.Digest(r.TokenHash), ExpiresAt: r.ExpiresAt.Unix(), ConsumedAt: consumed})
}
func (s *Store) InsertToken(ctx context.Context, t domain.ActionToken) error {
	v := t.Snapshot()
	var uid *string
	if v.UserID != "" {
		n := string(v.UserID)
		uid = &n
	}
	return conflict(s.db.WithContext(ctx).Create(&tokenRow{Pending: v.Pending, ID: string(v.ID), UserID: uid, Email: string(v.Email), Purpose: string(v.Purpose), TokenHash: string(v.Hash), ExpiresAt: time.Unix(v.ExpiresAt, 0).UTC(), CreatedAt: time.Now().UTC()}).Error)
}
func (s *Store) SaveToken(ctx context.Context, t domain.ActionToken) error {
	v := t.Snapshot()
	if v.ConsumedAt == nil {
		return domain.ErrInvalidToken
	}
	r := s.db.WithContext(ctx).Model(&tokenRow{}).Where("id=? AND consumed_at IS NULL", v.ID).Updates(map[string]any{"consumed_at": time.Unix(*v.ConsumedAt, 0).UTC(), "pending": ""})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrInvalidToken
	}
	return nil
}
func (s *Store) InvalidateTokens(ctx context.Context, target string, p domain.TokenPurpose, now time.Time) error {
	q := s.db.WithContext(ctx).Model(&tokenRow{}).Where("purpose=? AND consumed_at IS NULL", p)
	if p == domain.PasswordReset {
		q = q.Where("user_id=?", target)
	} else {
		q = q.Where("email=?", target)
	}
	return q.Updates(map[string]any{"consumed_at": now, "pending": ""}).Error
}
func (s *Store) AccountProfile(ctx context.Context, id string) (contracts.AccountProfile, error) {
	var r userRow
	if err := s.db.WithContext(ctx).First(&r, "id=?", id).Error; err != nil {
		return contracts.AccountProfile{}, missing(err)
	}
	return profile(r), nil
}

// EligibleAccount holds the account lock until the bound transaction ends and returns only qualification data.
// EligibleAccount 持有账号锁直至绑定事务结束，仅返回资格资料。
func (s *Store) EligibleAccount(ctx context.Context, id string) (contracts.AccountProfile, error) {
	a, err := s.Account(ctx, id, true)
	if err != nil {
		return contracts.AccountProfile{}, err
	}
	v := a.Snapshot()
	return contracts.AccountProfile{ID: string(v.ID), Email: string(v.Email), DisplayName: v.DisplayName, Active: v.Status == domain.AccountActive, EmailVerified: v.VerifiedAt != nil}, nil
}
func (s *Store) AccountProfiles(ctx context.Context, ids []string) (map[string]contracts.AccountProfile, error) {
	if len(ids) > 100 {
		return nil, domain.ErrConflict
	}
	out := make(map[string]contracts.AccountProfile, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var rows []userRow
	if err := s.db.WithContext(ctx).Where("id IN ?", ids).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.ID] = profile(r)
	}
	if len(out) != len(ids) {
		return nil, domain.ErrNotFound
	}
	return out, nil
}
func profile(r userRow) contracts.AccountProfile {
	return contracts.AccountProfile{ID: r.ID, Email: r.NormalizedEmail, DisplayName: r.DisplayName, Active: r.Status == "active", EmailVerified: r.EmailVerifiedAt != nil}
}
func (s *Store) SaveOAuthFlow(ctx context.Context, key string, f application.OAuthFlow) error {
	if s.cache == nil {
		return domain.ErrUnavailable
	}
	body, err := application.EncodeFlow(f)
	if err != nil {
		return err
	}
	ttl := time.Until(time.Unix(f.ExpiresAt, 0))
	if ttl <= 0 {
		return domain.ErrInvalidToken
	}
	return s.cache.Set(ctx, "identity:oauth:"+key, body, ttl)
}
func (s *Store) ConsumeOAuthFlow(ctx context.Context, key string) (application.OAuthFlow, error) {
	if s.cache == nil {
		return application.OAuthFlow{}, domain.ErrUnavailable
	}
	body, err := s.cache.Take(ctx, "identity:oauth:"+key)
	if errors.Is(err, ephemeral.ErrMissing) {
		return application.OAuthFlow{}, domain.ErrInvalidToken
	}
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return application.OAuthFlow{}, err
		}
		return application.OAuthFlow{}, fmt.Errorf("%w: consume OAuth state", domain.ErrUnavailable)
	}
	return application.DecodeFlow(body)
}
func missing(err error) error {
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

// HasAccounts checks whether local initialization has already happened in the bound transaction.
// HasAccounts 在绑定事务内检查本地初始化是否已经完成。
func (s *Store) HasAccounts(ctx context.Context) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&userRow{}).Count(&count).Error
	return count > 0, err
}
