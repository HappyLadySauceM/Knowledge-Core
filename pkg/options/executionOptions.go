package options

import (
	"github.com/spf13/viper"
	"time"
)

type ExecutionOptions struct {
	Concurrency int64         `mapstructure:"concurrency"`
	Capacity    int64         `mapstructure:"capacity"`
	Lease       time.Duration `mapstructure:"lease"`
	Timeout     time.Duration `mapstructure:"timeout"`
}

func NewExecutionOptions() ExecutionOptions {
	return ExecutionOptions{Concurrency: 2, Capacity: 20, Lease: 30 * time.Second, Timeout: 5 * time.Minute}
}
func (o *ExecutionOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, []optionBinding{{key: "execution.concurrency", env: "KNOWLEDGE_CORE_EXECUTION_CONCURRENCY", value: o.Concurrency}, {key: "execution.capacity", env: "KNOWLEDGE_CORE_EXECUTION_CAPACITY", value: o.Capacity}, {key: "execution.lease", env: "KNOWLEDGE_CORE_EXECUTION_LEASE", value: o.Lease}, {key: "execution.timeout", env: "KNOWLEDGE_CORE_EXECUTION_TIMEOUT", value: o.Timeout}})
}
