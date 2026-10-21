package config

import (
	"errors"
	"net/url"
	"strings"
	"time"
)

// IdentityConfig contains authentication, OAuth, and web application settings.
// IdentityConfig 保存认证、OAuth 与 Web 应用配置。
type IdentityConfig struct {
	Enabled        bool          `mapstructure:"enabled"`
	CookieSecure   bool          `mapstructure:"cookie-secure"`
	SessionIdleTTL time.Duration `mapstructure:"session-idle-ttl"`
	SessionMaxTTL  time.Duration `mapstructure:"session-max-ttl"`
	GitHubClientID string        `mapstructure:"github-client-id"`
	GitHubSecret   string        `mapstructure:"github-client-secret"`
	GitHubCallback string        `mapstructure:"github-callback-url"`
	WebBaseURL     string        `mapstructure:"web-base-url"`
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
	if c.SessionIdleTTL < time.Second || c.SessionMaxTTL < c.SessionIdleTTL {
		errs = append(errs, errors.New("identity session TTLs must be at least one second and maximum TTL must cover idle TTL"))
	}
	if strings.TrimSpace(c.WebBaseURL) == "" {
		errs = append(errs, errors.New("identity.web-base-url is required"))
	} else if c.WebBaseURL == "*" {
		// "*" skips the configured-origin check in SameOriginCSRF for local development.
		// "*" 供本地开发跳过 SameOriginCSRF 的配置来源检查。
	} else if parsed, err := url.Parse(c.WebBaseURL); err != nil || parsed.Hostname() == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.ForceQuery || parsed.Fragment != "" || (parsed.Scheme != "https" && !(parsed.Scheme == "http" && (parsed.Hostname() == "localhost" || parsed.Hostname() == "127.0.0.1"))) {
		errs = append(errs, errors.New("identity.web-base-url must be HTTPS without credentials, query or fragment; HTTP is allowed only for localhost"))
	}
	if (c.GitHubClientID == "") != (c.GitHubSecret == "") {
		errs = append(errs, errors.New("GitHub client ID and secret must be configured together"))
	}
	if c.GitHubClientID != "" && c.GitHubCallback == "" {
		errs = append(errs, errors.New("identity.github-callback-url is required when GitHub login is configured"))
	} else if c.GitHubCallback != "" {
		parsed, err := url.Parse(c.GitHubCallback)
		if err != nil || parsed.Hostname() == "" || parsed.Scheme != "https" || parsed.User != nil || parsed.Fragment != "" {
			errs = append(errs, errors.New("identity.github-callback-url must be an HTTPS URL without credentials or fragment"))
		}
	}
	return errors.Join(errs...)
}
