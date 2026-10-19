package config

import (
	"encoding/base64"
	"errors"
	"net/url"
)

// AgentConfig is startup-only; an absent master key does not disable document service.
// AgentConfig 仅启动时生效；缺少主密钥不影响文档服务。
type AgentConfig struct {
	MasterKey        string   `mapstructure:"master-key" json:"-"`
	AllowedEndpoints []string `mapstructure:"allowed-endpoints"`
}

func (c AgentConfig) Validate() error {
	if c.MasterKey != "" {
		key, e := base64.StdEncoding.DecodeString(c.MasterKey)
		if e != nil || len(key) != 32 {
			return errors.New("agent.master-key must be a base64 32-byte key")
		}
	}
	if len(c.AllowedEndpoints) > 32 {
		return errors.New("too many allowed agent endpoints")
	}
	for _, value := range c.AllowedEndpoints {
		u, e := url.Parse(value)
		if e != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("invalid allowed agent endpoint")
		}
	}
	return nil
}
