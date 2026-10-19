package svc

import (
	"context"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// TestStartupHonorsDeadline bounds connection checks when peers accept but never reply.
// TestStartupHonorsDeadline 验证对端接受连接但不回复时，连接检查仍遵守启动期限。
func TestStartupHonorsDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var peers []net.Conn
	var accept sync.WaitGroup
	accept.Add(1)
	go func() {
		defer accept.Done()
		for {
			peer, err := listener.Accept()
			if err != nil {
				return
			}
			peers = append(peers, peer)
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		accept.Wait()
		for _, peer := range peers {
			peer.Close()
		}
	})

	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Server:   config.ServerConfig(options.NewServerOptions()),
		Database: config.DatabaseConfig(options.NewPostgreSQLOptions()),
		Cache:    config.CacheConfig(options.NewRedisOptions()),
		Logging:  config.LoggingConfig(options.NewLoggingOptions()),
		Swagger:  config.SwaggerConfig(options.NewSwaggerOptions()),
		Media:    config.MediaConfig(options.NewMediaOptions()),
	}
	cfg.Database.Driver = "postgres"
	cfg.Cache.Driver = "redis"
	cfg.Database.Password = "database-secret-probe"
	cfg.Cache.Password = "cache-secret-probe"
	cfg.Database.Host, cfg.Database.Port = host, port
	cfg.Cache.Host, cfg.Cache.Port = host, port
	cfg.Cache.MinIdleConns = 0
	cfg.Cache.ReadTimeout = 2 * time.Second
	cfg.Server.StartupTimeout = 100 * time.Millisecond
	started := time.Now()
	service, err := NewServiceContext(context.Background(), cfg)
	elapsed := time.Since(started)
	if service != nil {
		service.Close()
		t.Fatal("silent dependencies unexpectedly initialized")
	}
	if err == nil {
		t.Fatal("expected a connection check error")
	}
	if strings.Contains(err.Error(), cfg.Database.Password) || strings.Contains(err.Error(), cfg.Cache.Password) {
		t.Fatal("startup error exposed credentials")
	}
	if elapsed >= time.Second {
		t.Fatalf("startup checks took %s, exceeding the 100ms deadline allowance", elapsed)
	}
}

type lifecycleOutbox struct{}

func (lifecycleOutbox) Claim(ctx context.Context) (*notificationapp.OutboxMessage, error) {
	return nil, ctx.Err()
}
func (lifecycleOutbox) Complete(context.Context, string, int) error { return nil }
func (lifecycleOutbox) Retry(context.Context, string, int, time.Duration) (notificationapp.RetryResult, error) {
	return notificationapp.RetryScheduled, nil
}
func (lifecycleOutbox) Sweep(ctx context.Context, _ int) (int64, error) { return 0, ctx.Err() }
func (lifecycleOutbox) Stats(ctx context.Context) (notificationapp.OutboxStats, error) {
	return notificationapp.OutboxStats{}, ctx.Err()
}

type lifecycleTransport struct{}

func (lifecycleTransport) Send(context.Context, string, string, string) error { return nil }

// TestWorkersDrainWithoutMetricsListener verifies cancellation and duplicate-start protection.
// TestWorkersDrainWithoutMetricsListener 验证取消排空和重复启动保护，不创建指标监听器。
func TestWorkersDrainWithoutMetricsListener(t *testing.T) {
	worker, err := notificationapp.NewService(lifecycleOutbox{}, lifecycleTransport{}, make([]byte, 32), notificationapp.WorkerConfig{WorkerCount: 1, PollInterval: time.Second, SendTimeout: 10 * time.Second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	service := &ServiceContext{Notification: worker}
	if err := service.Start(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if err := service.Start(context.Background(), nil); err == nil {
		t.Fatal("duplicate worker start accepted")
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	if service.workerCancel != nil || service.workerDone != nil {
		t.Fatal("worker resources remained after shutdown")
	}
	if err := service.Start(context.Background(), nil); err == nil {
		t.Fatal("closed service restarted its worker")
	}
}
