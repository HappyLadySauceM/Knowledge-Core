package registry

import (
	"context"
	"errors"
)

// NoopRegistry is the default registry: it validates locally and publishes
// nothing. It keeps call sites registry-ready while the service runs standalone
// or behind a platform load balancer.
// NoopRegistry 是默认的注册中心实现：只做本地校验，不发布任何实例。它让调用点
// 提前具备接入能力，而服务可独立运行或挂在平台负载均衡之后。
type NoopRegistry struct{}

// NewNoopRegistry returns the default no-op registry.
// NewNoopRegistry 返回默认的空实现注册中心。
func NewNoopRegistry() *NoopRegistry { return &NoopRegistry{} }

// Compile-time proof that the default implementation satisfies the contract.
// 编译期证明默认实现满足契约。
var _ Registry = (*NoopRegistry)(nil)

// Register validates the registration and discards it.
// Register 校验注册信息后丢弃。
func (NoopRegistry) Register(_ context.Context, reg Registration) error {
	if err := reg.Validate(); err != nil {
		return err
	}
	return nil
}

// Deregister accepts any identifier because nothing was published.
// Deregister 接受任意标识，因为没有发布任何实例。
func (NoopRegistry) Deregister(_ context.Context, instanceID string) error {
	if instanceID == "" {
		return errors.New("instance id is required")
	}
	return nil
}

// Watch never yields instances; it blocks until ctx is canceled so callers can
// be written against the real contract.
// Watch 永不产生实例；它会阻塞到 ctx 取消，使调用方可以按真实契约编写。
func (NoopRegistry) Watch(ctx context.Context, _ string, _ func([]Instance)) error {
	<-ctx.Done()
	return ctx.Err()
}

// Close releases nothing.
// Close 无需释放任何资源。
func (NoopRegistry) Close() error { return nil }
