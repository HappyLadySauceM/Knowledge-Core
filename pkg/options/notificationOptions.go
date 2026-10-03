package options

import (
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// NotificationOptions owns email delivery settings and binds credentials from environment variables only.
// NotificationOptions 管理邮件投递设置，并仅通过环境变量绑定凭据。
type NotificationOptions struct {
	SMTPHost                 string        `mapstructure:"smtp-host"`
	SMTPPort                 int           `mapstructure:"smtp-port"`
	SMTPUsername             string        `mapstructure:"smtp-username"`
	SMTPPassword             string        `mapstructure:"smtp-password"`
	SMTPFrom                 string        `mapstructure:"smtp-from"`
	SMTPAllowUnauthenticated bool          `mapstructure:"smtp-allow-unauthenticated"`
	PayloadEncryptionKey     string        `mapstructure:"payload-encryption-key"`
	WorkerCount              int           `mapstructure:"worker-count"`
	PollInterval             time.Duration `mapstructure:"poll-interval"`
	SendTimeout              time.Duration `mapstructure:"send-timeout"`
	MetricsListenAddress     string        `mapstructure:"metrics-listen-address"`
}

// NewNotificationOptions returns defaults for SMTP delivery.
// NewNotificationOptions 返回 SMTP 投递默认值。
func NewNotificationOptions() NotificationOptions {
	return NotificationOptions{
		SMTPPort: 587, WorkerCount: 4, PollInterval: time.Second,
		SendTimeout: 10 * time.Second, MetricsListenAddress: "127.0.0.1:9090",
	}
}

func (o *NotificationOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "notification.smtp-host", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_HOST", flag: "notification-smtp-host", usage: "SMTP hostname", value: o.SMTPHost, target: &o.SMTPHost},
		{key: "notification.smtp-port", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_PORT", flag: "notification-smtp-port", usage: "SMTP port", value: o.SMTPPort, target: &o.SMTPPort},
		{key: "notification.smtp-username", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_USERNAME", value: o.SMTPUsername},
		{key: "notification.smtp-password", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_PASSWORD", value: o.SMTPPassword},
		{key: "notification.smtp-from", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_FROM", flag: "notification-smtp-from", usage: "Verified SMTP sender address", value: o.SMTPFrom, target: &o.SMTPFrom},
		{key: "notification.smtp-allow-unauthenticated", env: "KNOWLEDGE_CORE_NOTIFICATION_SMTP_ALLOW_UNAUTHENTICATED", flag: "notification-smtp-allow-unauthenticated", usage: "Allow SMTP relay without authentication", value: o.SMTPAllowUnauthenticated, target: &o.SMTPAllowUnauthenticated},
		{key: "notification.payload-encryption-key", env: "KNOWLEDGE_CORE_NOTIFICATION_PAYLOAD_ENCRYPTION_KEY", value: o.PayloadEncryptionKey},
		{key: "notification.worker-count", env: "KNOWLEDGE_CORE_NOTIFICATION_WORKER_COUNT", flag: "notification-worker-count", usage: "Maximum concurrent email deliveries", value: o.WorkerCount, target: &o.WorkerCount},
		{key: "notification.poll-interval", env: "KNOWLEDGE_CORE_NOTIFICATION_POLL_INTERVAL", flag: "notification-poll-interval", usage: "Email outbox polling interval", value: o.PollInterval, target: &o.PollInterval},
		{key: "notification.send-timeout", env: "KNOWLEDGE_CORE_NOTIFICATION_SEND_TIMEOUT", flag: "notification-send-timeout", usage: "Maximum duration of one SMTP delivery", value: o.SendTimeout, target: &o.SendTimeout},
		{key: "notification.metrics-listen-address", env: "KNOWLEDGE_CORE_NOTIFICATION_METRICS_LISTEN_ADDRESS", flag: "notification-metrics-listen-address", usage: "Private Prometheus metrics listen address", value: o.MetricsListenAddress, target: &o.MetricsListenAddress},
	}
}

// AddFlags registers only non-secret notification flags.
// AddFlags 仅注册非敏感通知命令行参数。
func (o *NotificationOptions) AddFlags(fs *pflag.FlagSet) { addFlags(fs, o.bindings()) }

// BindViper registers notification defaults and explicit environment variables.
// BindViper 注册通知默认值与显式环境变量。
func (o *NotificationOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered non-secret notification flags to their configuration keys.
// BindFlags 将已注册的非敏感通知参数映射到配置键。
func (o *NotificationOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
