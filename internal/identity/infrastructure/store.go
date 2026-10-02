package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	securitycrypto "github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db    *gorm.DB
	cache *redis.Client
}

// NewStore builds a PostgreSQL identity repository with Redis OAuth state storage.
// NewStore 构建 PostgreSQL 身份仓储和 Redis OAuth 状态存储。
func NewStore(db *gorm.DB, cache *redis.Client) *Store { return &Store{db: db, cache: cache} }

type userRow struct {
	ID              string `gorm:"primaryKey;type:uuid"`
	Email           string
	NormalizedEmail string `gorm:"uniqueIndex;size:254"`
	DisplayName     string
	Status          string
	EmailVerifiedAt *time.Time
	SecurityVersion int64
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (userRow) TableName() string { return "users" }

type credentialRow struct {
	UserID       string `gorm:"primaryKey;type:uuid"`
	PasswordHash string
	ChangedAt    time.Time
}

func (credentialRow) TableName() string { return "password_credentials" }

type tokenRow struct {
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

type outboxRow struct {
	ID          string `gorm:"primaryKey;type:uuid"`
	Recipient   string
	Subject     string
	Ciphertext  string
	State       string `gorm:"index"`
	Attempts    int
	AvailableAt time.Time `gorm:"index"`
	LockedUntil *time.Time
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

func (outboxRow) TableName() string { return "email_outbox" }

type identityRow struct {
	ID        string `gorm:"primaryKey;type:uuid"`
	UserID    string `gorm:"type:uuid;uniqueIndex:ux_external_identity_user_provider"`
	Provider  string `gorm:"uniqueIndex:ux_external_identity_user_provider;uniqueIndex:ux_external_identity_subject"`
	Subject   string `gorm:"uniqueIndex:ux_external_identity_subject"`
	Email     string
	CreatedAt time.Time
}

func (identityRow) TableName() string { return "external_identities" }

func (s *Store) EmailExists(ctx context.Context, email string) (bool, error) {
	var n int64
	e := s.db.WithContext(ctx).Model(&userRow{}).Where("normalized_email = ?", email).Count(&n).Error
	return n > 0, e
}
func (s *Store) CreateTokenAndMail(ctx context.Context, t application.Token, m application.OutboxMessage) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		if e := tx.Create(&tokenRow{ID: t.ID, Email: t.Email, Purpose: t.Purpose, TokenHash: t.Hash, ExpiresAt: time.Unix(t.ExpiresAt, 0).UTC(), CreatedAt: now}).Error; e != nil {
			return e
		}
		return tx.Create(outbox(m)).Error
	})
}
func outbox(m application.OutboxMessage) *outboxRow {
	return &outboxRow{ID: m.ID, Recipient: m.Recipient, Subject: m.Subject, Ciphertext: m.Body, State: "pending", AvailableAt: time.Unix(m.AvailableAt, 0).UTC(), ExpiresAt: time.Unix(m.ExpiresAt, 0).UTC(), CreatedAt: time.Now().UTC()}
}

func (s *Store) ConsumeRegistration(ctx context.Context, hash, password, name, _ string) (application.User, error) {
	var result application.User
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		now := time.Now().UTC()
		var t tokenRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?", hash, "email-verification", now).First(&t).Error; e != nil {
			return domain.ErrInvalidToken
		}
		userID, e := securitycrypto.NewID()
		if e != nil {
			return e
		}
		u := userRow{ID: userID, Email: t.Email, NormalizedEmail: t.Email, DisplayName: name, Status: "active", EmailVerifiedAt: &now, SecurityVersion: 1, CreatedAt: now, UpdatedAt: now}
		if e := tx.Create(&u).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return domain.ErrConflict
			}
			return e
		}
		if e := tx.Create(&credentialRow{UserID: u.ID, PasswordHash: password, ChangedAt: now}).Error; e != nil {
			return e
		}
		if e := tx.Model(&t).Update("consumed_at", now).Error; e != nil {
			return e
		}
		if e := tx.Model(&tokenRow{}).Where("email = ? AND purpose = ? AND consumed_at IS NULL", t.Email, "email-verification").Update("consumed_at", now).Error; e != nil {
			return e
		}
		result = user(u)
		return nil
	})
	return result, err
}
func (s *Store) LoginRecord(ctx context.Context, email string) (application.LoginRecord, error) {
	var u userRow
	e := s.db.WithContext(ctx).Where("normalized_email = ?", email).First(&u).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return application.LoginRecord{}, nil
	}
	if e != nil {
		return application.LoginRecord{}, e
	}
	return s.loginRecord(ctx, u)
}
func (s *Store) LoginRecordByID(ctx context.Context, id string) (application.LoginRecord, error) {
	var u userRow
	e := s.db.WithContext(ctx).First(&u, "id = ?", id).Error
	if e != nil {
		return application.LoginRecord{}, missing(e)
	}
	return s.loginRecord(ctx, u)
}
func (s *Store) loginRecord(ctx context.Context, u userRow) (application.LoginRecord, error) {
	var c credentialRow
	e := s.db.WithContext(ctx).First(&c, "user_id = ?", u.ID).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		e = nil
	}
	return application.LoginRecord{User: user(u), PasswordHash: c.PasswordHash}, e
}

func (s *Store) CreateSession(ctx context.Context, u application.User, v application.Session) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var locked userRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'active'", u.ID).First(&locked).Error; e != nil {
			return missing(e)
		}
		if locked.SecurityVersion != v.SecurityVersion {
			return domain.ErrInvalidToken
		}
		var current []sessionRow
		now := time.Now().UTC()
		if e := tx.Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", u.ID, now).Order("created_at ASC").Find(&current).Error; e != nil {
			return e
		}
		if len(current) >= 10 {
			for _, old := range current[:len(current)-9] {
				if e := tx.Model(&old).Update("revoked_at", now).Error; e != nil {
					return e
				}
			}
		}
		return tx.Create(&sessionRow{ID: v.ID, UserID: u.ID, TokenHash: v.TokenHash, SecurityVersion: v.SecurityVersion, AuthTime: time.Unix(v.AuthTime, 0).UTC(), LastSeenAt: time.Unix(v.LastSeenAt, 0).UTC(), ExpiresAt: time.Unix(v.ExpiresAt, 0).UTC(), CSRFHash: v.CSRFHash, CreatedAt: now}).Error
	})
}
func (s *Store) Authenticate(ctx context.Context, hash string, now int64) (application.Session, application.User, error) {
	var r sessionRow
	if e := s.db.WithContext(ctx).Where("token_hash = ? AND revoked_at IS NULL AND expires_at > ?", hash, time.Unix(now, 0).UTC()).First(&r).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return application.Session{}, application.User{}, domain.ErrInvalidToken
		}
		return application.Session{}, application.User{}, fmt.Errorf("%w: load session", domain.ErrUnavailable)
	}
	var u userRow
	if e := s.db.WithContext(ctx).Where("id = ? AND status = 'active' AND security_version = ?", r.UserID, r.SecurityVersion).First(&u).Error; e != nil {
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return application.Session{}, application.User{}, domain.ErrInvalidToken
		}
		return application.Session{}, application.User{}, fmt.Errorf("%w: load session account", domain.ErrUnavailable)
	}
	return session(r), user(u), nil
}
func (s *Store) TouchSession(ctx context.Context, id string, now int64) error {
	return s.db.WithContext(ctx).Model(&sessionRow{}).Where("id = ? AND revoked_at IS NULL", id).Update("last_seen_at", time.Unix(now, 0).UTC()).Error
}
func (s *Store) SetSessionCSRF(ctx context.Context, id, hash string) error {
	return s.db.WithContext(ctx).Model(&sessionRow{}).Where("id = ? AND revoked_at IS NULL", id).Update("csrf_hash", hash).Error
}
func (s *Store) RevokeSession(ctx context.Context, u, id string, now int64) error {
	return s.db.WithContext(ctx).Model(&sessionRow{}).Where("user_id = ? AND id = ? AND revoked_at IS NULL", u, id).Update("revoked_at", time.Unix(now, 0).UTC()).Error
}
func (s *Store) RevokeAll(ctx context.Context, u string, now int64) error {
	return s.db.WithContext(ctx).Model(&sessionRow{}).Where("user_id = ? AND revoked_at IS NULL", u).Update("revoked_at", time.Unix(now, 0).UTC()).Error
}
func (s *Store) ListSessions(ctx context.Context, u string, now int64) ([]application.Session, error) {
	var rows []sessionRow
	e := s.db.WithContext(ctx).Where("user_id = ? AND revoked_at IS NULL AND expires_at > ?", u, time.Unix(now, 0).UTC()).Order("last_seen_at DESC").Find(&rows).Error
	out := make([]application.Session, 0, len(rows))
	for _, r := range rows {
		out = append(out, session(r))
	}
	return out, e
}
func (s *Store) User(ctx context.Context, id string) (application.User, error) {
	var u userRow
	e := s.db.WithContext(ctx).Where("id = ? AND status = 'active'", id).First(&u).Error
	return user(u), missing(e)
}

func (s *Store) RequestReset(ctx context.Context, email string, t application.Token, m application.OutboxMessage) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u userRow
		e := tx.Where("normalized_email = ? AND status = 'active' AND email_verified_at IS NOT NULL", email).First(&u).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		now := time.Now().UTC()
		if e := tx.Model(&tokenRow{}).Where("user_id = ? AND purpose = ? AND consumed_at IS NULL", u.ID, "password-reset").Update("consumed_at", now).Error; e != nil {
			return e
		}
		uid := u.ID
		r := tokenRow{ID: t.ID, UserID: &uid, Email: email, Purpose: t.Purpose, TokenHash: t.Hash, ExpiresAt: time.Unix(t.ExpiresAt, 0).UTC(), CreatedAt: now}
		if e := tx.Create(&r).Error; e != nil {
			return e
		}
		return tx.Create(outbox(m)).Error
	})
}
func (s *Store) ResetPassword(ctx context.Context, hash, password string, now int64) (string, error) {
	var uid string
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var t tokenRow
		at := time.Unix(now, 0).UTC()
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ? AND purpose = ? AND consumed_at IS NULL AND expires_at > ?", hash, "password-reset", at).First(&t).Error; e != nil || t.UserID == nil {
			return domain.ErrInvalidToken
		}
		uid = *t.UserID
		var account userRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'active'", uid).First(&account).Error; e != nil {
			return domain.ErrInvalidToken
		}
		credential := credentialRow{UserID: uid, PasswordHash: password, ChangedAt: at}
		if e := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}}, DoUpdates: clause.AssignmentColumns([]string{"password_hash", "changed_at"})}).Create(&credential).Error; e != nil {
			return e
		}
		if e := tx.Model(&userRow{}).Where("id = ?", uid).Update("security_version", gorm.Expr("security_version + 1")).Error; e != nil {
			return e
		}
		return tx.Model(&tokenRow{}).Where("user_id = ? AND purpose = ? AND consumed_at IS NULL", uid, "password-reset").Update("consumed_at", at).Error
	})
	return uid, e
}
func (s *Store) ChangePassword(ctx context.Context, u, expectedHash string, expectedVersion int64, password string, now int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var account userRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND status = 'active'", u).First(&account).Error; e != nil {
			return missing(e)
		}
		if account.SecurityVersion != expectedVersion {
			return domain.ErrInvalidCredentials
		}
		at := time.Unix(now, 0).UTC()
		result := tx.Model(&credentialRow{}).Where("user_id = ? AND password_hash = ?", u, expectedHash).Updates(map[string]any{"password_hash": password, "changed_at": at})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return domain.ErrInvalidCredentials
		}
		return tx.Model(&userRow{}).Where("id = ?", u).Update("security_version", gorm.Expr("security_version + 1")).Error
	})
}

func (s *Store) CreateGitHubUser(ctx context.Context, subject, email, name, id string, now int64) (application.User, error) {
	var result application.User
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		at := time.Unix(now, 0).UTC()
		if name == "" {
			name = email
		}
		u := userRow{ID: id, Email: email, NormalizedEmail: email, DisplayName: name, Status: "active", EmailVerifiedAt: &at, SecurityVersion: 1, CreatedAt: at, UpdatedAt: at}
		if e := tx.Create(&u).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return domain.ErrAccountLinkRequired
			}
			return e
		}
		identityID, e := securitycrypto.NewID()
		if e != nil {
			return e
		}
		if e := tx.Create(&identityRow{ID: identityID, UserID: id, Provider: "github", Subject: subject, Email: email, CreatedAt: at}).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return domain.ErrConflict
			}
			return e
		}
		result = user(u)
		return nil
	})
	return result, e
}
func (s *Store) FindGitHubUser(ctx context.Context, subject string) (application.User, error) {
	var r identityRow
	if e := s.db.WithContext(ctx).Where("provider = ? AND subject = ?", "github", subject).First(&r).Error; e != nil {
		return application.User{}, missing(e)
	}
	return s.User(ctx, r.UserID)
}
func (s *Store) LinkGitHub(ctx context.Context, id, subject, email string) (int64, error) {
	var nextVersion int64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u userRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", id).Error; e != nil {
			return missing(e)
		}
		var n int64
		if e := tx.Model(&identityRow{}).Where("user_id = ?", id).Count(&n).Error; e != nil {
			return e
		}
		if n > 0 {
			return domain.ErrConflict
		}
		identityID, e := securitycrypto.NewID()
		if e != nil {
			return e
		}
		if e := tx.Create(&identityRow{ID: identityID, UserID: id, Provider: "github", Subject: subject, Email: email, CreatedAt: time.Now().UTC()}).Error; e != nil {
			if errors.Is(e, gorm.ErrDuplicatedKey) {
				return domain.ErrConflict
			}
			return e
		}
		if e := tx.Model(&u).Update("security_version", gorm.Expr("security_version + 1")).Error; e != nil {
			return e
		}
		nextVersion = u.SecurityVersion + 1
		return nil
	})
	return nextVersion, err
}
func (s *Store) UnlinkGitHub(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var u userRow
		if e := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", id).Error; e != nil {
			return missing(e)
		}
		var c, n int64
		if e := tx.Model(&credentialRow{}).Where("user_id = ?", id).Count(&c).Error; e != nil {
			return e
		}
		if e := tx.Model(&identityRow{}).Where("user_id = ?", id).Count(&n).Error; e != nil {
			return e
		}
		if c == 0 && n <= 1 {
			return domain.ErrConflict
		}
		if e := tx.Where("user_id = ? AND provider = ?", id, "github").Delete(&identityRow{}).Error; e != nil {
			return e
		}
		return tx.Model(&u).Update("security_version", gorm.Expr("security_version + 1")).Error
	})
}
func (s *Store) ClaimMail(ctx context.Context, now int64) (*application.OutboxMessage, error) {
	var msg *application.OutboxMessage
	e := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		at := time.Unix(now, 0).UTC()
		if e := tx.Model(&outboxRow{}).Where("expires_at <= ? AND state IN ?", at, []string{"pending", "sending"}).Updates(map[string]any{"state": "failed", "ciphertext": "", "locked_until": nil}).Error; e != nil {
			return e
		}
		var r outboxRow
		e := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("expires_at > ? AND ((state = 'pending' AND available_at <= ?) OR (state = 'sending' AND locked_until < ?))", at, at, at).Order("available_at").First(&r).Error
		if errors.Is(e, gorm.ErrRecordNotFound) {
			return nil
		}
		if e != nil {
			return e
		}
		until := at.Add(time.Minute)
		if e := tx.Model(&r).Updates(map[string]any{"state": "sending", "attempts": r.Attempts + 1, "locked_until": until}).Error; e != nil {
			return e
		}
		msg = &application.OutboxMessage{ID: r.ID, Recipient: r.Recipient, Subject: r.Subject, Body: r.Ciphertext, ExpiresAt: r.ExpiresAt.Unix(), Attempts: r.Attempts + 1}
		return nil
	})
	return msg, e
}
func (s *Store) CompleteMail(ctx context.Context, id string) error {
	return s.db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", id).Updates(map[string]any{"state": "sent", "ciphertext": "", "locked_until": nil}).Error
}
func (s *Store) RetryMail(ctx context.Context, id string, next int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var r outboxRow
		if e := tx.First(&r, "id = ?", id).Error; e != nil {
			return e
		}
		state := "pending"
		fields := map[string]any{"state": state, "available_at": time.Unix(next, 0).UTC(), "locked_until": nil}
		if r.Attempts >= 5 || !r.ExpiresAt.After(time.Now().UTC()) {
			fields["state"] = "failed"
			fields["ciphertext"] = ""
		}
		return tx.Model(&r).Updates(fields).Error
	})
}
func (s *Store) SaveOAuthFlow(ctx context.Context, key string, f application.OAuthFlow) error {
	if s.cache == nil {
		return domain.ErrUnavailable
	}
	body, e := application.EncodeFlow(f)
	if e != nil {
		return e
	}
	ttl := time.Until(time.Unix(f.ExpiresAt, 0))
	if ttl <= 0 {
		return domain.ErrInvalidToken
	}
	return s.cache.Set(ctx, "identity:oauth:"+key, body, ttl).Err()
}
func (s *Store) ConsumeOAuthFlow(ctx context.Context, key string) (application.OAuthFlow, error) {
	if s.cache == nil {
		return application.OAuthFlow{}, domain.ErrUnavailable
	}
	body, e := s.cache.GetDel(ctx, "identity:oauth:"+key).Result()
	if errors.Is(e, redis.Nil) {
		return application.OAuthFlow{}, domain.ErrInvalidToken
	}
	if e != nil {
		return application.OAuthFlow{}, fmt.Errorf("%w: consume GitHub authorization state", domain.ErrUnavailable)
	}
	flow, err := application.DecodeFlow(body)
	if err != nil {
		return application.OAuthFlow{}, fmt.Errorf("%w: decode GitHub authorization state", domain.ErrUnavailable)
	}
	return flow, nil
}

func user(r userRow) application.User {
	var verifiedAt *int64
	if r.EmailVerifiedAt != nil {
		value := r.EmailVerifiedAt.Unix()
		verifiedAt = &value
	}
	return application.User{ID: r.ID, Email: r.Email, DisplayName: r.DisplayName, Status: r.Status, EmailVerifiedAt: verifiedAt, SecurityVersion: r.SecurityVersion}
}
func session(r sessionRow) application.Session {
	var revokedAt *int64
	if r.RevokedAt != nil {
		value := r.RevokedAt.Unix()
		revokedAt = &value
	}
	return application.Session{ID: r.ID, UserID: r.UserID, TokenHash: r.TokenHash, SecurityVersion: r.SecurityVersion, AuthTime: r.AuthTime.Unix(), LastSeenAt: r.LastSeenAt.Unix(), ExpiresAt: r.ExpiresAt.Unix(), RevokedAt: revokedAt, CSRFHash: r.CSRFHash}
}
func missing(e error) error {
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return e
}
