package options

import (
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// IdentityOptions owns safe identity settings and binds secrets from environment variables only.
// IdentityOptions 管理非敏感认证设置，并仅通过环境变量绑定秘密。
type IdentityOptions struct {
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

// NewIdentityOptions returns disabled auth defaults suitable for existing local setups.
// NewIdentityOptions 返回不会改变现有本地启动行为的默认认证设置。
func NewIdentityOptions() IdentityOptions {
	return IdentityOptions{CookieSecure: true, SessionIdleTTL: 30 * time.Minute, SessionMaxTTL: 7 * 24 * time.Hour, SMTPPort: 587}
}

func (o *IdentityOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "identity.enabled", env: "KNOWLEDGE_CORE_IDENTITY_ENABLED", flag: "identity-enabled", usage: "Enable identity and organization routes", value: o.Enabled, target: &o.Enabled},
		{key: "identity.cookie-secure", env: "KNOWLEDGE_CORE_IDENTITY_COOKIE_SECURE", flag: "identity-cookie-secure", usage: "Require Secure authentication cookies", value: o.CookieSecure, target: &o.CookieSecure},
		{key: "identity.session-idle-ttl", env: "KNOWLEDGE_CORE_IDENTITY_SESSION_IDLE_TTL", flag: "identity-session-idle-ttl", usage: "Idle session lifetime", value: o.SessionIdleTTL, target: &o.SessionIdleTTL},
		{key: "identity.session-max-ttl", env: "KNOWLEDGE_CORE_IDENTITY_SESSION_MAX_TTL", flag: "identity-session-max-ttl", usage: "Absolute session lifetime", value: o.SessionMaxTTL, target: &o.SessionMaxTTL},
		{key: "identity.token-encryption-key", env: "KNOWLEDGE_CORE_IDENTITY_TOKEN_ENCRYPTION_KEY", value: o.TokenEncryptionKey},
		{key: "identity.github-client-id", env: "KNOWLEDGE_CORE_IDENTITY_GITHUB_CLIENT_ID", value: o.GitHubClientID},
		{key: "identity.github-client-secret", env: "KNOWLEDGE_CORE_IDENTITY_GITHUB_CLIENT_SECRET", value: o.GitHubSecret},
		{key: "identity.github-callback-url", env: "KNOWLEDGE_CORE_IDENTITY_GITHUB_CALLBACK_URL", value: o.GitHubCallback},
		{key: "identity.smtp-host", env: "KNOWLEDGE_CORE_IDENTITY_SMTP_HOST", flag: "identity-smtp-host", usage: "SMTP hostname", value: o.SMTPHost, target: &o.SMTPHost},
		{key: "identity.smtp-port", env: "KNOWLEDGE_CORE_IDENTITY_SMTP_PORT", flag: "identity-smtp-port", usage: "SMTP port", value: o.SMTPPort, target: &o.SMTPPort},
		{key: "identity.smtp-username", env: "KNOWLEDGE_CORE_IDENTITY_SMTP_USERNAME", value: o.SMTPUsername},
		{key: "identity.smtp-password", env: "KNOWLEDGE_CORE_IDENTITY_SMTP_PASSWORD", value: o.SMTPPassword},
		{key: "identity.smtp-from", env: "KNOWLEDGE_CORE_IDENTITY_SMTP_FROM", flag: "identity-smtp-from", usage: "Verified SMTP sender address", value: o.SMTPFrom, target: &o.SMTPFrom},
		{key: "identity.web-base-url", env: "KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL", flag: "identity-web-base-url", usage: "HTTPS web application base URL", value: o.WebBaseURL, target: &o.WebBaseURL},
	}
}

// AddFlags registers only non-secret identity flags.
// AddFlags 仅注册非敏感认证命令行参数。
func (o *IdentityOptions) AddFlags(fs *pflag.FlagSet) { addFlags(fs, o.bindings()) }

// BindViper registers identity defaults and explicit environment variables.
// BindViper 注册认证默认值与显式环境变量。
func (o *IdentityOptions) BindViper(v *viper.Viper) error { return bindDefaultsAndEnv(v, o.bindings()) }

// BindFlags maps registered non-secret identity flags to their configuration keys.
// BindFlags 将已注册的非敏感认证参数映射到配置键。
func (o *IdentityOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
