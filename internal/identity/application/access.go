package application

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	n "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
	"time"
)

type Channel struct {
	Enabled   bool   `json:"Enabled"`
	HasSecret bool   `json:"HasSecret"`
	ClientID  string `json:"ClientID"`
	Secret    string `json:"Secret"`
	Callback  string `json:"Callback"`
}
type AuthSettings struct {
	Version  int64              `json:"Version"`
	Ready    bool               `json:"Ready"`
	Force    bool               `json:"Force"`
	Channels map[string]Channel `json:"Channels"`
}
type AccessConfig struct {
	OwnerID          func(context.Context) (string, error)
	Mail             n.MailManager
	Key              []byte
	Initial          Channel
	Client           func(string, Channel) GitHubProvider
	RegistrationOpen func(context.Context) (bool, error)
	Memory, Proxy    bool
}

func (s *Service) AccessEnabled() bool      { return s.deps.Access != nil }
func (s *Service) Deployment() (bool, bool) { return s.deps.Access.Memory, s.deps.Access.Proxy }
func (s *Service) Mail() n.MailManager      { return s.deps.Access.Mail }
func (s *Service) authSettings(ctx context.Context) (AuthSettings, error) {
	cfg := s.deps.Access
	out := AuthSettings{Channels: map[string]Channel{}}
	if cfg == nil {
		return out, nil
	}
	out.Ready = len(cfg.Key) == 32
	var encrypted string
	v, e := s.deps.Security.LoadSetting(ctx, "oauth", &encrypted)
	if e != nil {
		return out, e
	}
	if v != 0 {
		if !out.Ready {
			return out, ErrUnavailable
		}
		raw, e := cryptoutil.NewCrypto(cfg.Key).Open(encrypted)
		if e != nil {
			return out, ErrUnavailable
		}
		if json.Unmarshal([]byte(raw), &out.Channels) != nil {
			return out, ErrUnavailable
		}
	} else {
		out.Channels["github"] = cfg.Initial
	}
	out.Version = v
	for _, key := range []string{"github", "google", "qq", "wechat"} {
		ch := out.Channels[key]
		ch.HasSecret = ch.Secret != ""
		ch.Callback = s.webURL + "/api/v1/auth/oauth/" + key + "/callback"
		out.Channels[key] = ch
	}
	return out, nil
}
func (s *Service) AuthSettings(ctx context.Context) (AuthSettings, error) {
	out, e := s.authSettings(ctx)
	for key, ch := range out.Channels {
		ch.Secret = ""
		out.Channels[key] = ch
	}
	return out, e
}
func (s *Service) SaveAuth(ctx context.Context, in AuthSettings) (int64, error) {
	prev, e := s.authSettings(ctx)
	if e != nil || prev.Version != in.Version || !prev.Ready || len(in.Channels) != 4 {
		return 0, ErrConflict
	}
	var off, on []string
	for key, old := range prev.Channels {
		ch, ok := in.Channels[key]
		if !ok {
			return 0, ErrConflict
		}
		if ch.Secret == "" && ch.ClientID == old.ClientID {
			ch.Secret = old.Secret
		}
		if ch.Enabled {
			if strings.TrimSpace(ch.ClientID) == "" || strings.TrimSpace(ch.Secret) == "" || s.webURL == "*" {
				return 0, ErrConflict
			}
			on = append(on, key)
		} else if old.Enabled {
			off = append(off, key)
		}
		if old.ClientID != "" && old.ClientID != ch.ClientID && old.Enabled {
			return 0, ErrConflict
		}
		in.Channels[key] = ch
	}
	if len(off) > 0 && !in.Force {
		num, e := s.deps.Security.Affected(ctx, off, on)
		if e != nil || num > 0 {
			return num, e
		}
	}
	raw, e := json.Marshal(in.Channels)
	if e != nil {
		return 0, e
	}
	data, e := cryptoutil.NewCrypto(s.deps.Access.Key).Seal(string(raw))
	if e != nil {
		return 0, e
	}
	return 0, s.deps.Security.SaveSetting(ctx, "oauth", data, in.Version)
}
func (s *Service) Identities(ctx context.Context, uid string) (map[string]bool, bool, bool, error) {
	a, e := s.deps.Accounts.Account(ctx, uid, false)
	v := a.Snapshot()
	bound := map[string]bool{}
	for _, x := range v.Credentials() {
		k, _, _ := x.Values()
		bound[k] = true
	}
	return bound, v.PasswordHash != "", v.VerifiedAt != nil && v.Email != domain.BootstrapEmail, e
}
func (s *Service) Recent(ctx context.Context, session Session, password bool) bool {
	if !recentAuthentication(session.AuthTime, time.Now()) {
		return false
	}
	if !password {
		return true
	}
	rows, e := s.deps.Security.SessionEvents(ctx, []string{session.ID})
	if e != nil {
		return false
	}
	for _, r := range rows {
		if r.Kind == "reauth" || r.Kind == "password" || r.Kind == "login" && r.Detail == "password" {
			return true
		}
	}
	return false
}
func (s *Service) SetPassword(ctx context.Context, current Session, password string) (AuthenticationResult, error) {
	if !s.Recent(ctx, current, false) {
		return AuthenticationResult{}, ErrReauthenticationRequired
	}
	a, e := s.deps.Accounts.Account(ctx, current.UserID, false)
	if e != nil || a.Snapshot().PasswordHash != "" {
		return AuthenticationResult{}, ErrConflict
	}
	if e = domain.ValidatePassword(password); e != nil {
		return AuthenticationResult{}, e
	}
	hash, e := s.deps.Passwords.Hash(ctx, password)
	if e != nil {
		return AuthenticationResult{}, e
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	return s.withSession(ctx, a, seed, current.ID, func(x *domain.Account) error { return x.ResetPassword(hash) })
}
func (s *Service) Unbind(ctx context.Context, current Session, key string) (AuthenticationResult, error) {
	a, e := s.deps.Accounts.Account(ctx, current.UserID, false)
	if e != nil {
		return AuthenticationResult{}, e
	}
	if !s.Recent(ctx, current, a.Snapshot().PasswordHash != "") {
		return AuthenticationResult{}, ErrReauthenticationRequired
	}
	cfg, e := s.AuthSettings(ctx)
	if e != nil {
		return AuthenticationResult{}, e
	}
	enabled := map[string]bool{}
	for k, v := range cfg.Channels {
		enabled[k] = v.Enabled
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	return s.withSession(ctx, a, seed, current.ID, func(x *domain.Account) error { return x.UnbindExternal(key, enabled) })
}
func (s *Service) alert(ctx context.Context, v SecurityEvent) {
	if s.deps.Access == nil || s.deps.Access.Mail == nil {
		return
	}
	cfg, e := s.Mail().Settings(ctx)
	if e != nil || !cfg.Enabled || !cfg.Alerts {
		return
	}
	var recipients []string
	if v.Level == "high" && s.deps.Access.OwnerID != nil {
		if owner, e := s.deps.Access.OwnerID(ctx); e == nil {
			if u, e := s.Me(ctx, owner); e == nil && u.EmailVerifiedAt != nil && u.Email != "" && u.Email != domain.BootstrapEmail {
				recipients = append(recipients, u.Email)
			}
		}
	}
	if domain.ValidID(v.UserID) {
		u, e := s.Me(ctx, v.UserID)
		if e == nil && u.EmailVerifiedAt != nil && u.Email != domain.BootstrapEmail && (len(recipients) == 0 || recipients[0] != u.Email) {
			recipients = append(recipients, u.Email)
		}
	}
	for _, addr := range recipients {
		key := "alert:" + digest(addr+"|"+v.Kind+"|"+v.UserID)
		if e := s.deps.State.Update(ctx, []string{key}, 30*time.Minute, func(vals []string) error {
			if vals[0] != "" {
				return ErrConflict
			}
			vals[0] = "1"
			return nil
		}); e != nil {
			continue
		}
		now := time.Now().UTC()
		msg, e := s.deps.EmailPreparer.Prepare(ctx, n.EmailCommand{Template: "security-alert", Recipient: addr, AvailableAt: now, ExpiresAt: now.Add(time.Hour), Variables: map[string]string{"action_url": s.webURL + "/account?event=" + v.Kind}})
		if e == nil {
			_ = s.deps.Work.Within(ctx, func(tx Transaction) error { return tx.Emails.Enqueue(ctx, msg) })
		}
	}
}

type pendingReader struct {
	Username, Hash string
	Version        int64
}

func (s *Service) VerifyAddress(ctx context.Context, uid, email, username, password string) error {
	cfg, e := s.Mail().Settings(ctx)
	if e != nil || !cfg.Enabled || uid == "" && !cfg.Verify {
		return ErrUnavailable
	}
	addr, e := domain.NewEmail(email)
	if e != nil {
		return e
	}
	var pending pendingReader
	if uid == "" {
		if _, e = domain.ValidateChosenUsername(username); e != nil {
			return e
		}
		if e = domain.ValidatePassword(password); e != nil {
			return e
		}
		pending.Username = username
		pending.Hash, e = s.deps.Passwords.Hash(ctx, password)
		if e != nil {
			return e
		}
	} else {
		u, e := s.Me(ctx, uid)
		if e != nil || addr == domain.BootstrapEmail || u.Email != domain.BootstrapEmail && (u.EmailVerifiedAt != nil || u.Email != "" && u.Email != string(addr)) {
			return ErrConflict
		}
		pending.Version = u.SecurityVersion
	}
	data, e := json.Marshal(pending)
	if e != nil {
		return e
	}
	raw, e := randomSecret()
	if e != nil {
		return e
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	end := now.Add(verificationTTL)
	msg, e := s.deps.EmailPreparer.Prepare(ctx, n.EmailCommand{Template: n.TemplateEmailVerification, Recipient: string(addr), AvailableAt: now, ExpiresAt: end, Variables: map[string]string{"action_url": s.webURL + "/verify-email?token=" + raw}})
	if e != nil {
		return ErrUnavailable
	}
	t, e := domain.NewToken(domain.TokenState{ID: domain.TokenID(id), UserID: domain.AccountID(uid), Email: addr, Pending: string(data), Hash: domain.Digest(digest(raw)), Purpose: domain.EmailVerification, ExpiresAt: end.Unix()}, now)
	if e != nil {
		return e
	}
	return s.deps.Work.Within(ctx, func(tx Transaction) error {
		if e := tx.Accounts.LockEmail(ctx, string(addr)); e != nil {
			return e
		}
		existing, e := tx.Accounts.AccountByEmail(ctx, string(addr))
		if e == nil && string(existing.Snapshot().ID) != uid {
			return nil
		}
		if e != nil && !errors.Is(e, ErrNotFound) {
			return e
		}
		if e = tx.Tokens.InvalidateTokens(ctx, string(addr), domain.EmailVerification, now); e != nil {
			return e
		}
		if e = tx.Tokens.InsertToken(ctx, t); e != nil {
			return e
		}
		return tx.Emails.Enqueue(ctx, msg)
	})
}
func (s *Service) ConfirmAddress(ctx context.Context, raw, uid, password string) error {
	t, e := s.deps.Tokens.Token(ctx, digest(raw), false)
	if e != nil {
		return tokenError(e)
	}
	v := t.Snapshot()
	var pending pendingReader
	if v.ConsumedAt != nil || v.ExpiresAt <= time.Now().Unix() || v.Purpose != domain.EmailVerification || json.Unmarshal([]byte(v.Pending), &pending) != nil {
		return ErrInvalidToken
	}
	if v.UserID == "" {
		valid, e := s.deps.Passwords.Verify(ctx, pending.Hash, password)
		if e != nil || !valid {
			return ErrInvalidCredentials
		}
		open, e := s.deps.Access.RegistrationOpen(ctx)
		if e != nil || !open {
			return ErrConflict
		}
	} else if string(v.UserID) != uid {
		return ErrInvalidToken
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return e
	}
	return s.deps.Work.Within(ctx, func(tx Transaction) error {
		if e := tx.Accounts.LockEmail(ctx, string(v.Email)); e != nil {
			return e
		}
		var a domain.Account
		var err error
		if v.UserID == "" {
			a, err = domain.NewReader(domain.AccountID(id), v.Email, pending.Username, pending.Hash)
		} else {
			a, err = tx.Accounts.Account(ctx, uid, true)
			if err == nil && a.Snapshot().SecurityVersion != pending.Version {
				return ErrConflict
			}
		}
		if err != nil {
			return err
		}
		token, e := tx.Tokens.Token(ctx, digest(raw), true)
		if e != nil {
			return tokenError(e)
		}
		now := time.Now().UTC()
		if e = token.Consume(domain.EmailVerification, now); e != nil {
			return e
		}
		if e = a.VerifyEmail(v.Email, now); e != nil {
			return e
		}
		if v.UserID == "" {
			e = tx.Accounts.InsertAccount(ctx, a)
		} else {
			if e = tx.Tokens.InvalidateTokens(ctx, uid, domain.PasswordReset, now); e != nil {
				return e
			}
			e = tx.Accounts.SaveAccount(ctx, a)
		}
		if e != nil {
			return e
		}
		return tx.Tokens.SaveToken(ctx, token)
	})
}

func (s *Service) platform() string {
	if s.provider == "" {
		return "github"
	}
	return s.provider
}
func (s Service) channel(ctx context.Context, key string) (*Service, error) {
	cfg, e := s.authSettings(ctx)
	if e != nil {
		return nil, e
	}
	ch, ok := cfg.Channels[key]
	if !ok || !ch.Enabled {
		return nil, ErrUnavailable
	}
	s.provider = key
	s.providerVersion = cfg.Version
	s.deps.GitHub = s.deps.Access.Client(key, ch)
	return &s, nil
}
func (s *Service) BeginOAuth(ctx context.Context, key, intent string, current Session) (string, string, error) {
	client, e := s.channel(ctx, key)
	if e != nil {
		return "", "", e
	}
	if intent == OAuthLink {
		_, password, _, e := s.Identities(ctx, current.UserID)
		if e != nil || !s.Recent(ctx, current, password) {
			return "", "", ErrReauthenticationRequired
		}
	}
	return client.BeginGitHub(ctx, BeginGitHubCommand{Intent: intent, UserID: current.UserID, SessionID: current.ID, AuthTime: current.AuthTime})
}
func (s *Service) CompleteOAuth(ctx context.Context, key string, in CompleteGitHubCommand) (AuthenticationResult, string, error) {
	client, e := s.channel(ctx, key)
	if e != nil {
		return AuthenticationResult{}, "", e
	}
	flow, e := client.consumeGitHubFlow(ctx, in)
	if e != nil {
		return AuthenticationResult{}, "", e
	}
	profile, e := client.exchangeGitHubProfile(ctx, in, flow)
	if e != nil {
		return AuthenticationResult{}, "", e
	}
	cfg, e := s.AuthSettings(ctx)
	if e != nil || cfg.Version != flow.Version || !cfg.Channels[key].Enabled {
		return AuthenticationResult{}, "", ErrUnavailable
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, "", e
	}
	var result AuthenticationResult
	if flow.Intent == OAuthLogin {
		result, e = client.completeGitHubLogin(ctx, in, profile, seed)
	} else {
		result, e = client.completeBoundGitHub(ctx, in, flow, profile, seed)
	}
	return result, flow.Intent, e
}
