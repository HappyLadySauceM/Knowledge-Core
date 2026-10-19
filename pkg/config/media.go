package config

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"time"
)

// MediaConfig is startup-only; S3 credentials are deployment secrets, not user-facing URLs.
// MediaConfig 仅在启动时读取；S3 凭据是部署秘密，不是面向用户的 URL。
type MediaConfig struct {
	Driver        string        `mapstructure:"driver"`
	LocalRoot     string        `mapstructure:"local-root"`
	MaxFileBytes  int64         `mapstructure:"max-file-bytes"`
	QuotaBytes    int64         `mapstructure:"quota-bytes"`
	UploadTimeout time.Duration `mapstructure:"upload-timeout"`
	S3Endpoint    string        `mapstructure:"s3-endpoint"`
	S3Bucket      string        `mapstructure:"s3-bucket"`
	S3Region      string        `mapstructure:"s3-region"`
	S3Secure      bool          `mapstructure:"s3-secure"`
	S3AccessKey   string        `mapstructure:"s3-access-key" json:"-"`
	S3SecretKey   string        `mapstructure:"s3-secret-key" json:"-"`
}

func (c MediaConfig) Validate() error {
	if c.MaxFileBytes < 1 || c.MaxFileBytes > 1<<30 || c.QuotaBytes < c.MaxFileBytes || c.QuotaBytes > 1<<40 || c.UploadTimeout < time.Second || c.UploadTimeout > 10*time.Minute {
		return errors.New("media requires bounded file, quota and upload limits")
	}
	switch c.Driver {
	case "local":
		if strings.TrimSpace(c.LocalRoot) == "" {
			return errors.New("media local-root is required")
		}
	case "s3":
		u, e := url.Parse("https://" + c.S3Endpoint)
		if e != nil || u.Host != c.S3Endpoint || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Hostname() == "" {
			return errors.New("invalid media S3 endpoint")
		}
		if _, _, e := net.SplitHostPort(c.S3Endpoint); strings.Contains(c.S3Endpoint, ":") && e != nil {
			return errors.New("invalid media S3 endpoint port")
		}
		if c.S3Bucket == "" || c.S3AccessKey == "" || c.S3SecretKey == "" {
			return errors.New("media S3 bucket and credentials are required")
		}
	default:
		return errors.New("unsupported media driver")
	}
	return nil
}
