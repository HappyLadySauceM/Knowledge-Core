// Package observability owns technical telemetry without importing business contexts.
// Package observability 管理技术遥测，不导入业务上下文。
package observability

import (
	"errors"
	"math"
	"net"
	"net/url"
	"strings"
)

// Config defines restart-only resource, secure transport and root-sampling settings.
// Config 定义需重启的资源、安全传输和根采样设置。
type Config struct {
	Enabled     bool    `mapstructure:"enabled"`
	ServiceName string  `mapstructure:"service-name"`
	Environment string  `mapstructure:"environment"`
	Endpoint    string  `mapstructure:"otlp-endpoint"`
	CAFile      string  `mapstructure:"ca-file"`
	CertFile    string  `mapstructure:"cert-file"`
	KeyFile     string  `mapstructure:"key-file"`
	SampleRatio float64 `mapstructure:"sample-ratio"`
}

// Validate requires secure remote OTLP and allows loopback HTTP receivers for tests.
// Validate 要求远端 OTLP 安全传输，允许测试接收器使用回环 HTTP。
func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	if strings.TrimSpace(c.ServiceName) == "" || strings.TrimSpace(c.Environment) == "" || math.IsNaN(c.SampleRatio) || math.IsInf(c.SampleRatio, 0) || c.SampleRatio < 0 || c.SampleRatio > 1 {
		return errors.New("invalid observability resource or sampling configuration")
	}
	u, err := url.Parse(c.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("invalid observability OTLP base URL")
	}
	ip := net.ParseIP(u.Hostname())
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()))) {
		return errors.New("remote OTLP endpoint requires HTTPS")
	}
	if u.Scheme == "http" && (c.CAFile != "" || c.CertFile != "" || c.KeyFile != "") {
		return errors.New("OTLP TLS material requires HTTPS")
	}
	if (c.CertFile == "") != (c.KeyFile == "") {
		return errors.New("OTLP client certificate and key must be configured together")
	}
	return nil
}
