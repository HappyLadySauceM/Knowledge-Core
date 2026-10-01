package registry

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestNoopRegistryValidatesRegistration proves the default assembly is usable
// and rejects unusable registrations.
// TestNoopRegistryValidatesRegistration 证明默认实现可用，并会拒绝无效注册。
func TestNoopRegistryValidatesRegistration(t *testing.T) {
	registry := NewNoopRegistry()
	reg := Registration{ServiceName: "knowledge-core", InstanceID: "api-1", Address: "127.0.0.1", Port: 8081, TTL: 10 * time.Second}
	if err := registry.Register(context.Background(), reg); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := registry.Register(context.Background(), Registration{}); err == nil {
		t.Fatal("empty registration accepted, want validation errors")
	} else if !strings.Contains(err.Error(), "service name") {
		t.Fatalf("error = %v, want a service name error", err)
	}
	if err := registry.Deregister(context.Background(), ""); err == nil {
		t.Fatal("empty instance id accepted, want an error")
	}
	if err := registry.Deregister(context.Background(), "api-1"); err != nil {
		t.Fatalf("deregister: %v", err)
	}
	if err := registry.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

// TestNoopRegistryWatchBlocksUntilCancel matches the Registry contract.
// TestNoopRegistryWatchBlocksUntilCancel 与 Registry 契约保持一致。
func TestNoopRegistryWatchBlocksUntilCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	err := NewNoopRegistry().Watch(ctx, "knowledge-core", func([]Instance) { t.Error("unexpected instance list") })
	if err == nil || !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Fatalf("Watch = %v, want it to block until the deadline", err)
	}
}
