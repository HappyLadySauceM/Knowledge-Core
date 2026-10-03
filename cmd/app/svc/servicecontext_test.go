package svc

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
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
	}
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

func notificationServiceForLifecycleTest(t *testing.T, metrics *notificationinfra.Metrics) *notificationapp.Service {
	t.Helper()
	service, err := notificationapp.NewService(lifecycleOutbox{}, lifecycleTransport{}, make([]byte, 32), notificationapp.WorkerConfig{
		WorkerCount: 1, PollInterval: time.Second, SendTimeout: 10 * time.Second,
	}, metrics)
	if err != nil {
		t.Fatalf("create notification service: %v", err)
	}
	return service
}

func TestNotificationMetricsListenerStartsAndShutsDownWithServiceContext(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := probe.Addr().String()
	if err := probe.Close(); err != nil {
		t.Fatal(err)
	}
	metrics, err := notificationinfra.NewMetrics()
	if err != nil {
		t.Fatal(err)
	}
	service := &ServiceContext{Notification: notificationServiceForLifecycleTest(t, metrics), metrics: metrics, metricsAddr: address}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := service.Start(ctx, nil); err != nil {
		t.Fatalf("start notification worker and metrics listener: %v", err)
	}
	client := &http.Client{Timeout: time.Second}
	response, err := client.Get("http://" + address + "/metrics")
	if err != nil {
		t.Fatalf("scrape notification metrics: %v", err)
	}
	body, readErr := io.ReadAll(response.Body)
	_ = response.Body.Close()
	if readErr != nil || response.StatusCode != http.StatusOK || !strings.Contains(string(body), "knowledge_core_notification_outbox_messages") {
		t.Fatalf("metrics response status=%d error=%v body=%q", response.StatusCode, readErr, body)
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close service context: %v", err)
	}
	conn, err := net.DialTimeout("tcp", address, 100*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		t.Fatal("metrics listener remained open after service shutdown")
	}
}

func TestMetricsListenerBindFailureDoesNotStartWorkers(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	metrics, err := notificationinfra.NewMetrics()
	if err != nil {
		t.Fatal(err)
	}
	service := &ServiceContext{Notification: notificationServiceForLifecycleTest(t, metrics), metrics: metrics, metricsAddr: listener.Addr().String()}
	if err := service.Start(context.Background(), nil); err == nil {
		t.Fatal("metrics listener bind conflict was not returned")
	}
	if service.workerCancel != nil || service.workerDone != nil || service.metricsServer != nil {
		t.Fatal("worker or metrics server started despite listener bind failure")
	}
	if err := service.Close(); err != nil {
		t.Fatalf("close failed-start service context: %v", err)
	}
}
