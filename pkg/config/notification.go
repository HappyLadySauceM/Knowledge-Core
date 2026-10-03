package config

import (
	"encoding/base64"
	"errors"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"
)

// NotificationConfig contains email transport and outbox-payload encryption settings.
// NotificationConfig 保存邮件传输与发件箱载荷加密配置。
type NotificationConfig struct {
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

// Validate requires complete secure delivery settings when identity features can enqueue email.
// Validate 在身份功能可能创建邮件任务时要求完整且安全的投递配置。
func (c NotificationConfig) Validate(required bool) error {
	if !required {
		return nil
	}
	var errs []error
	if c.WorkerCount < 1 || c.WorkerCount > 32 {
		errs = append(errs, errors.New("notification.worker-count must be between 1 and 32"))
	}
	if c.PollInterval < 100*time.Millisecond || c.PollInterval > 30*time.Second {
		errs = append(errs, errors.New("notification.poll-interval must be between 100ms and 30s"))
	}
	if c.SendTimeout < time.Second || c.SendTimeout > time.Minute {
		errs = append(errs, errors.New("notification.send-timeout must be between 1s and 1m"))
	}
	if !validPrivateListenAddress(c.MetricsListenAddress) {
		errs = append(errs, errors.New("notification.metrics-listen-address must use a loopback or private IP and a valid port"))
	}
	if strings.TrimSpace(c.SMTPHost) == "" || c.SMTPPort < 1 || c.SMTPPort > 65535 || strings.TrimSpace(c.SMTPFrom) == "" {
		errs = append(errs, errors.New("notification SMTP host, port, and sender are required"))
	}
	if c.SMTPAllowUnauthenticated {
		if c.SMTPUsername != "" || c.SMTPPassword != "" {
			errs = append(errs, errors.New("notification SMTP credentials must be empty when unauthenticated relay is enabled"))
		}
	} else if c.SMTPUsername == "" || c.SMTPPassword == "" {
		errs = append(errs, errors.New("notification SMTP username and password are required unless unauthenticated relay is explicitly enabled"))
	}
	if _, err := mail.ParseAddress(c.SMTPFrom); err != nil {
		errs = append(errs, errors.New("notification.smtp-from must be a valid email address"))
	}
	key, err := base64.StdEncoding.DecodeString(c.PayloadEncryptionKey)
	if err != nil || len(key) != 32 {
		errs = append(errs, errors.New("notification.payload-encryption-key must be base64 encoded 32-byte key"))
	}
	return errors.Join(errs...)
}

func validPrivateListenAddress(address string) bool {
	host, rawPort, err := net.SplitHostPort(address)
	if err != nil {
		return false
	}
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}
