package config

import (
	"encoding/base64"
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

// IdentityConfig contains authentication, OAuth, and mail transport settings.
// IdentityConfig 保存认证、OAuth 与邮件传输配置。
type IdentityConfig struct {
	Enabled            bool          `mapstructure:"enabled"`
	CookieSecure       bool          `mapstructure:"cookie-secure"`
	SessionIdleTTL     time.Duration `mapstructure:"session-idle-ttl"`
	SessionMaxTTL      time.Duration `mapstructure:"session-max-ttl"`
	TokenEncryptionKey string        `mapstructure:"token-encryption-key"`
	GitHubClientID     string        `mapstructure:"github-client-id"`
	GitHubSecret       string        `mapstructure:"github-client-secret"`
	GitHubCallback     string        `mapstructure:"github-callback-url"`
	SMTPHost           string        `mapstructure:"smtp-host"`
	SMTPPort           int           `mapstructure:"smtp-port"`
	SMTPUsername       string        `mapstructure:"smtp-username"`
	SMTPPassword       string        `mapstructure:"smtp-password"`
	SMTPFrom           string        `mapstructure:"smtp-from"`
	WebBaseURL         string        `mapstructure:"web-base-url"`
}

// Validate rejects incomplete or insecure settings when authentication is enabled.
// Validate 在启用认证时拒绝不完整或不安全的设置。
func (c IdentityConfig) Validate() error {
	if !c.Enabled {
		return nil
	}
	var errs []error
	if !c.CookieSecure {
		errs = append(errs, errors.New("identity.cookie-secure must remain enabled"))
	}
	if c.SessionIdleTTL <= 0 || c.SessionMaxTTL < c.SessionIdleTTL {
		errs = append(errs, errors.New("identity session TTLs must be positive and maximum TTL must cover idle TTL"))
	}
	key, err := base64.StdEncoding.DecodeString(c.TokenEncryptionKey)
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("identity.token-encryption-key must be base64 encoded 32-byte key"))
	}
	if strings.TrimSpace(c.SMTPHost) == "" || c.SMTPPort < 1 || c.SMTPPort > 65535 || strings.TrimSpace(c.SMTPFrom) == "" {
		errs = append(errs, errors.New("identity SMTP host, port, and sender are required"))
	}
	if (c.SMTPUsername == "") != (c.SMTPPassword == "") {
		errs = append(errs, errors.New("identity SMTP username and password must be configured together"))
	}
	if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
		errs = append(errs, errors.New("identity.smtp-from must be a valid email address"))
	}
	if strings.TrimSpace(c.WebBaseURL) == "" {
		errs = append(errs, errors.New("identity.web-base-url is required"))
	} else if parsed, err := url.ParseRequestURI(c.WebBaseURL); err != nil || parsed.Host == "" || (parsed.Scheme != "https" && parsed.Hostname() != "localhost" && parsed.Hostname() != "127.0.0.1") {
		errs = append(errs, errors.New("identity.web-base-url must be HTTPS except for localhost"))
	}
	if (c.GitHubClientID == "") != (c.GitHubSecret == "") {
		errs = append(errs, errors.New("GitHub client ID and secret must be configured together"))
	}
	if c.GitHubClientID != "" && c.GitHubCallback == "" {
		errs = append(errs, errors.New("identity.github-callback-url is required when GitHub login is configured"))
	} else if c.GitHubCallback != "" {
		parsed, err := url.ParseRequestURI(c.GitHubCallback)
		if err != nil || parsed.Host == "" || parsed.Scheme != "https" {
			errs = append(errs, errors.New("identity.github-callback-url must be an HTTPS URL"))
		}
	}
	return errors.Join(errs...)
}
