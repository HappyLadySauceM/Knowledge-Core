package router

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
)

// TestRouterUsesSharedStatusesAndKeepsSensitiveQueryValuesOutOfLogs.
// TestRouterUsesSharedStatusesAndKeepsSensitiveQueryValuesOutOfLogs 验证统一状态响应并避免记录敏感查询值。
func TestRouterUsesSharedStatusesAndKeepsSensitiveQueryValuesOutOfLogs(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, nil))
	routes, err := New(appoptions.NewOptions().RuntimeConfig(), log, testService(t))
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	missing := httptest.NewRecorder()
	routes.Engine.ServeHTTP(missing, httptest.NewRequest(http.MethodGet, "/missing?token=private-token", nil))
	if missing.Code != http.StatusNotFound || !strings.Contains(missing.Body.String(), `"code":404`) {
		t.Fatalf("unexpected missing-route response: %d %s", missing.Code, missing.Body.String())
	}
	wrongMethod := httptest.NewRecorder()
	routes.Engine.ServeHTTP(wrongMethod, httptest.NewRequest(http.MethodPost, "/api/v1/version", nil))
	if wrongMethod.Code != http.StatusMethodNotAllowed || !strings.Contains(wrongMethod.Body.String(), `"code":405`) {
		t.Fatalf("unexpected method response: %d %s", wrongMethod.Code, wrongMethod.Body.String())
	}
	if strings.Contains(logs.String(), "private-token") || strings.Contains(logs.String(), "token=") {
		t.Fatalf("sensitive query string appeared in request logs: %s", logs.String())
	}
}

// TestRouterSwaggerCanBeDisabledForProduction checks that disabled documentation routes are absent.
// TestRouterSwaggerCanBeDisabledForProduction 验证生产环境可以禁用 Swagger 路由。
func TestRouterSwaggerCanBeDisabledForProduction(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Swagger.Enabled = false
	routes, err := New(cfg, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), testService(t))
	if err != nil {
		t.Fatalf("create router with disabled Swagger: %v", err)
	}
	recorder := httptest.NewRecorder()
	routes.Engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))
	if recorder.Code != http.StatusNotFound {
		t.Fatalf("disabled Swagger route returned %d", recorder.Code)
	}
}

// TestRouterLiveProbeIsIndependentOfExternalDependencies verifies liveness remains available during dependency startup.
// TestRouterLiveProbeIsIndependentOfExternalDependencies 验证外部依赖尚未连接时仍可检查进程存活。
func TestRouterLiveProbeIsIndependentOfExternalDependencies(t *testing.T) {
	routes, err := New(appoptions.NewOptions().RuntimeConfig(), slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), testService(t))
	if err != nil {
		t.Fatalf("create router: %v", err)
	}
	recorder := httptest.NewRecorder()
	routes.Engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "alive") {
		t.Fatalf("unexpected liveness response: %d %s", recorder.Code, recorder.Body.String())
	}
}

func testService(t *testing.T) *svc.ServiceContext {
	t.Helper()
	r, e := observability.New(context.Background(), observability.Config{}, "test")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = r.Shutdown(context.Background()) })
	return &svc.ServiceContext{Observability: r}
}

func TestSwaggerRemainsAvailableWithSecurityHeaders(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Swagger.Enabled = true
	routes, err := New(cfg, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)), testService(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/swagger/index.html", "/swagger/swagger-ui-bundle.js", "/swagger/swagger-ui.css"} {
		response := httptest.NewRecorder()
		routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 200 || response.Header().Get("X-Content-Type-Options") != "nosniff" || response.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("Swagger resource %s: %d", path, response.Code)
		}
	}
}
