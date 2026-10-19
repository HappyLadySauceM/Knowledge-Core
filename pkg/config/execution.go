package config

import (
	"errors"
	"time"
)

type ExecutionConfig struct {
	Concurrency int64         `mapstructure:"concurrency"`
	Capacity    int64         `mapstructure:"capacity"`
	Lease       time.Duration `mapstructure:"lease"`
	Timeout     time.Duration `mapstructure:"timeout"`
}

func (c ExecutionConfig) WithDefaults() ExecutionConfig {
	if c.Concurrency == 0 {
		c.Concurrency = 2
	}
	if c.Capacity == 0 {
		c.Capacity = 20
	}
	if c.Lease == 0 {
		c.Lease = 30 * time.Second
	}
	if c.Timeout == 0 {
		c.Timeout = 5 * time.Minute
	}
	return c
}
func (c ExecutionConfig) Validate() error {
	c = c.WithDefaults()
	if c.Concurrency < 1 || c.Concurrency > 16 || c.Capacity < c.Concurrency || c.Capacity > 1000 || c.Lease < 3*time.Second || c.Lease > time.Minute || c.Timeout < time.Second || c.Timeout > 30*time.Minute {
		return errors.New("execution requires bounded concurrency, capacity, lease and timeout")
	}
	return nil
}
