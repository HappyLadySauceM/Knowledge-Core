// Package registry reserves the service registration and discovery contract.
// Package registry 预留服务注册与发现的契约。
//
// The API process currently runs without a service registry: NewNoopRegistry
// satisfies the interface and does nothing. Adapters for Nacos, Consul, or etcd
// implement the same interface without touching core business logic, because
// callers depend on Registry rather than a concrete implementation.
// 当前 API 进程不使用服务注册中心：NewNoopRegistry 满足该接口且不执行任何操作。
// Nacos、Consul 或 etcd 的适配器实现同一接口即可接入，由于调用方依赖 Registry
// 接口而非具体实现，因此无需改动核心业务逻辑。
package registry

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Registration describes one instance the process publishes to a registry.
// Registration 描述进程向注册中心发布的一个实例。
type Registration struct {
	// ServiceName is the discovery key consumers look up, for example "knowledge-core".
	// ServiceName 是消费方查找时使用的服务名，例如 "knowledge-core"。
	ServiceName string

	// InstanceID uniquely identifies this process; it is what Deregister removes.
	// InstanceID 唯一标识本进程，也是 Deregister 删除时使用的标识。
	InstanceID string

	// Address and Port are the dialable endpoint advertised to consumers.
	// Address 与 Port 是向消费方宣告的可连接端点。
	Address string
	Port    int

	// HealthCheckPath lets registries poll liveness, for example "/healthz".
	// HealthCheckPath 供注册中心轮询存活状态，例如 "/healthz"。
	HealthCheckPath string

	// Metadata carries version, zone, or weight hints for routing.
	// Metadata 携带版本、可用区或权重等路由提示。
	Metadata map[string]string

	// TTL is the heartbeat interval for registries that require renewal; zero
	// means the adapter chooses its own default.
	// TTL 是需要续约的注册中心的心跳间隔；为零时由适配器自行选择默认值。
	TTL time.Duration
}

// Validate rejects registrations that a registry could never route to.
// Validate 拒绝注册中心无法路由的注册信息。
func (r Registration) Validate() error {
	var errs []error
	if strings.TrimSpace(r.ServiceName) == "" {
		errs = append(errs, errors.New("registration service name is required"))
	}
	if strings.TrimSpace(r.InstanceID) == "" {
		errs = append(errs, errors.New("registration instance id is required"))
	}
	if strings.TrimSpace(r.Address) == "" {
		errs = append(errs, errors.New("registration address is required"))
	}
	if r.Port < 1 || r.Port > 65535 {
		errs = append(errs, fmt.Errorf("registration port must be between 1 and 65535: %d", r.Port))
	}
	return errors.Join(errs...)
}

// Instance is one discovered endpoint of a service.
// Instance 是服务被发现的一个端点。
type Instance struct {
	// ID is the registry's identifier for the instance, used to correlate updates.
	// ID 是注册中心为该实例分配的标识，用于关联更新。
	ID string

	// ServiceName echoes the discovery key the instance was found under.
	// ServiceName 回显发现该实例时使用的服务名。
	ServiceName string

	// Address and Port form the dialable endpoint.
	// Address 与 Port 组成可连接端点。
	Address string
	Port    int

	// Healthy reports the registry's last liveness verdict.
	// Healthy 报告注册中心最近一次的存活判定。
	Healthy bool

	// Metadata carries routing hints published by the instance.
	// Metadata 携带实例发布的路由提示。
	Metadata map[string]string
}

// Registry publishes one instance and tracks the instances of other services.
// Registry 发布单个实例，并跟踪其他服务的实例。
//
// Implementations must make Watch return once ctx is canceled and must tolerate
// repeated Close calls, matching the config.Source contract.
// 实现必须保证 ctx 取消后 Watch 返回，并且可以容忍重复调用 Close，
// 与 config.Source 契约保持一致。
type Registry interface {
	// Register publishes or renews one instance.
	// Register 发布或续约一个实例。
	Register(ctx context.Context, reg Registration) error

	// Deregister removes one instance, typically during graceful shutdown.
	// Deregister 移除一个实例，通常在优雅关闭时调用。
	Deregister(ctx context.Context, instanceID string) error

	// Watch blocks, notifying with the current instance list on every change,
	// and returns after ctx is canceled.
	// Watch 阻塞运行，每次变更时用当前实例列表回调通知，并在 ctx 取消后返回。
	Watch(ctx context.Context, service string, notify func([]Instance)) error

	// Close releases registry connections and stops heartbeats.
	// Close 释放注册中心连接并停止心跳。
	Close() error
}
