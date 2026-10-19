package options

import "github.com/spf13/viper"

type AgentOptions struct {
	MasterKey        string   `mapstructure:"master-key" json:"-"`
	AllowedEndpoints []string `mapstructure:"allowed-endpoints"`
}

func NewAgentOptions() AgentOptions { return AgentOptions{AllowedEndpoints: []string{}} }
func (o *AgentOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, []optionBinding{{key: "agent.master-key", env: "KNOWLEDGE_CORE_AGENT_MASTER_KEY", value: o.MasterKey}, {key: "agent.allowed-endpoints", env: "KNOWLEDGE_CORE_AGENT_ALLOWED_ENDPOINTS", value: o.AllowedEndpoints}})
}
