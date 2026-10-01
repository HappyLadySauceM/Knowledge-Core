package svc

import (
	"context"
	"net"
	"strconv"
	"sync"
	"testing"
	"time"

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
