package system

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
	"github.com/gin-gonic/gin"
)

type checkerFunc func(context.Context) error

func (f checkerFunc) CheckReady(ctx context.Context) error { return f(ctx) }

// TestReadyProbeRequiresTheLifecycleReadyFlag verifies both startup and successful ready responses.
// TestReadyProbeRequiresTheLifecycleReadyFlag 验证启动期间拒绝就绪并验证成功的就绪响应。
func TestReadyProbeRequiresTheLifecycleReadyFlag(t *testing.T) {
	called := false
	checker := checkerFunc(func(context.Context) error { called = true; return nil })
	var ready atomic.Bool
	engine := gin.New()
	Register(engine, checker, &ready, time.Second)

	starting := serveReady(engine)
	if starting.Code != http.StatusServiceUnavailable || called {
		t.Fatalf("startup probe = %d, checker called=%v", starting.Code, called)
	}
	ready.Store(true)
	started := serveReady(engine)
	if started.Code != http.StatusOK || !called {
		t.Fatalf("running probe = %d, checker called=%v", started.Code, called)
	}
}

// TestReadyProbeSharesOneBoundedDependencyTimeout verifies slow dependencies cannot block probes indefinitely.
// TestReadyProbeSharesOneBoundedDependencyTimeout 验证缓慢依赖不会无限期阻塞探针。
func TestReadyProbeSharesOneBoundedDependencyTimeout(t *testing.T) {
	checker := checkerFunc(func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	var ready atomic.Bool
	ready.Store(true)
	engine := gin.New()
	Register(engine, checker, &ready, 20*time.Millisecond)
	started := time.Now()
	recorder := serveReady(engine)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("slow dependency probe status = %d", recorder.Code)
	}
	if elapsed := time.Since(started); elapsed > time.Second {
		t.Fatalf("probe exceeded its bounded deadline: %s", elapsed)
	}
}

// TestReadyProbeHidesDependencyDiagnostics exposes only a stable public unavailable message.
// TestReadyProbeHidesDependencyDiagnostics 仅公开稳定的不可用消息，不返回依赖诊断细节。
func TestReadyProbeHidesDependencyDiagnostics(t *testing.T) {
	var ready atomic.Bool
	ready.Store(true)
	engine := gin.New()
	Register(engine, checkerFunc(func(context.Context) error { return errors.New("password must never be returned") }), &ready, time.Second)
	recorder := serveReady(engine)
	if recorder.Code != http.StatusServiceUnavailable || recorder.Body.String() == "" ||
		strings.Contains(recorder.Body.String(), "password must never be returned") {
		t.Fatalf("unexpected dependency failure response: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// serveReady issues one isolated in-memory readiness request.
// serveReady 在内存中发起一次独立的就绪探针请求。
func serveReady(engine *gin.Engine) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	return recorder
}

func TestReleaseResponsePreservesMigrationList(t *testing.T) {
	if releaseResponse(nil) != nil {
		t.Fatal("missing release must stay absent")
	}
	for _, rows := range []string{`null`, `[]`, `[{"name":"001.sql","sha256":"digest"}]`} {
		var release version.Release
		if err := json.Unmarshal([]byte(`{"version":"v1.2.3","migrations":{"sqlite":`+rows+`}}`), &release); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(releaseResponse(&release))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"migrations":{"sqlite":`+rows+`}`) || !strings.Contains(string(data), `"version":"v1.2.3"`) {
			t.Fatalf("unexpected release: %s", data)
		}
	}
}
