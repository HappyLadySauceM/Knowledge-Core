package middleware

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// TestRequestIDRejectsUnsafeInput rejects malformed caller IDs and preserves safe IDs.
// TestRequestIDRejectsUnsafeInput 拒绝格式错误的调用方 ID 并保留安全 ID。
func TestRequestIDRejectsUnsafeInput(t *testing.T) {
	engine := gin.New()
	engine.Use(RequestID())
	engine.GET("/id", func(c *gin.Context) { c.String(http.StatusOK, c.GetString("request_id")) })

	unsafe := httptest.NewRequest(http.MethodGet, "/id", nil)
	unsafe.Header.Set("X-Request-ID", "../arbitrary value")
	unsafeResponse := httptest.NewRecorder()
	engine.ServeHTTP(unsafeResponse, unsafe)
	if unsafeResponse.Code != 200 || len(unsafeResponse.Header().Get("X-Request-ID")) != 32 {
		t.Fatalf("unsafe ID was not replaced with a random ID: %#v", unsafeResponse.Header())
	}
	if got := unsafeResponse.Body.String(); strings.Contains(got, "/") || got != unsafeResponse.Header().Get("X-Request-ID") {
		t.Fatalf("invalid request ID was propagated: %q", got)
	}

	safe := httptest.NewRequest(http.MethodGet, "/id", nil)
	safe.Header.Set("X-Request-ID", "trace-id_42")
	safeResponse := httptest.NewRecorder()
	engine.ServeHTTP(safeResponse, safe)
	if safeResponse.Header().Get("X-Request-ID") != "trace-id_42" {
		t.Fatalf("safe ID was not preserved: %q", safeResponse.Header().Get("X-Request-ID"))
	}
}

// TestRecoverReturnsSafeJSONAndDoesNotLogThePanicValue protects logs from panic secrets.
// TestRecoverReturnsSafeJSONAndDoesNotLogThePanicValue 防止 panic 秘密进入响应或日志。
func TestRecoverReturnsSafeJSONAndDoesNotLogThePanicValue(t *testing.T) {
	var output bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&output, nil))
	engine := gin.New()
	engine.Use(RequestID(), Recover(log))
	engine.GET("/panic", func(*gin.Context) { panic("panic-secret-value") })
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if recorder.Code != http.StatusInternalServerError || strings.Contains(recorder.Body.String(), "panic-secret-value") {
		t.Fatalf("panic response is not safely hidden: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if strings.Contains(output.String(), "panic-secret-value") {
		t.Fatalf("panic value was logged: %s", output.String())
	}
}

// TestBodyLimitRejectsKnownOversizedBodiesBeforeCallingTheHandler.
// TestBodyLimitRejectsKnownOversizedBodiesBeforeCallingTheHandler 验证超大请求体在执行处理器前被拒绝。
func TestBodyLimitRejectsKnownOversizedBodiesBeforeCallingTheHandler(t *testing.T) {
	called := false
	engine := gin.New()
	engine.Use(LimitRequestBody(4))
	engine.POST("/upload", func(c *gin.Context) {
		called = true
		c.Status(http.StatusNoContent)
	})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("12345")))
	if recorder.Code != http.StatusRequestEntityTooLarge || called {
		t.Fatalf("oversized body was not rejected before the handler: status=%d called=%v", recorder.Code, called)
	}
}

func TestUploadBodyLimitOnlyAppliesToActiveRoutes(t *testing.T) {
	engine := gin.New()
	engine.Use(LimitRequestBody(4, UploadPolicy{MaxBytes: 8}))
	for _, tc := range []struct {
		route, path string
		want        int
	}{
		{"/api/v1/admin/uploads/:upload_id/bytes", "/api/v1/admin/uploads/u/bytes", http.StatusNoContent},
		{"/api/v1/mcp/uploads/:id/bytes", "/api/v1/mcp/uploads/u/bytes", http.StatusNoContent},
		{"/api/v1/organizations/:organization_id/uploads/:upload_id/bytes", "/api/v1/organizations/o/uploads/u/bytes", http.StatusRequestEntityTooLarge},
	} {
		engine.PUT(tc.route, func(c *gin.Context) { c.Status(http.StatusNoContent) })
		recorder := httptest.NewRecorder()
		engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodPut, tc.path, strings.NewReader("12345")))
		if recorder.Code != tc.want {
			t.Errorf("PUT %s returned %d, want %d", tc.path, recorder.Code, tc.want)
		}
	}
}

const retiredEventPath = "/api/v1/organizations/00000000-0000-4000-8000-000000000001/events"

// TestConcurrencyLimitFailsFastAndLeavesProbeRoutesAvailable verifies bounded admission and live probes.
// TestConcurrencyLimitFailsFastAndLeavesProbeRoutesAvailable 验证业务并发限制不阻塞探针。
func TestConcurrencyLimitFailsFastAndLeavesProbeRoutesAvailable(t *testing.T) {
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	engine := gin.New()
	engine.Use(LimitConcurrency(1))
	engine.GET("/hold", func(c *gin.Context) {
		entered <- struct{}{}
		<-release
		c.Status(http.StatusNoContent)
	})
	engine.GET("/livez", func(c *gin.Context) { c.Status(http.StatusOK) })

	firstResponse := httptest.NewRecorder()
	firstDone := make(chan struct{})
	go func() {
		engine.ServeHTTP(firstResponse, httptest.NewRequest(http.MethodGet, "/hold", nil))
		close(firstDone)
	}()
	<-entered
	secondResponse := httptest.NewRecorder()
	engine.ServeHTTP(secondResponse, httptest.NewRequest(http.MethodGet, "/hold", nil))
	retiredResponse := httptest.NewRecorder()
	engine.ServeHTTP(retiredResponse, httptest.NewRequest(http.MethodGet, retiredEventPath, nil))
	probeResponse := httptest.NewRecorder()
	engine.ServeHTTP(probeResponse, httptest.NewRequest(http.MethodGet, "/livez", nil))
	close(release)
	<-firstDone
	if retiredResponse.Code != http.StatusServiceUnavailable {
		t.Errorf("retired event path bypassed concurrency limit: %d", retiredResponse.Code)
	}
	if secondResponse.Code != http.StatusServiceUnavailable || probeResponse.Code != http.StatusOK || firstResponse.Code != http.StatusNoContent {
		t.Fatalf("unexpected concurrency results: first=%d second=%d probe=%d", firstResponse.Code, secondResponse.Code, probeResponse.Code)
	}
}

// TestRequestBodyWrapperAppliesMaxBytesReaderForUnknownContentLengths verifies chunked bodies remain bounded.
// TestRequestBodyWrapperAppliesMaxBytesReaderForUnknownContentLengths 验证未知长度的分块请求体同样受限。
func TestRequestBodyWrapperAppliesMaxBytesReaderForUnknownContentLengths(t *testing.T) {
	engine := gin.New()
	engine.Use(LimitRequestBody(4))
	engine.POST("/chunked", func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			c.Status(http.StatusRequestEntityTooLarge)
			return
		}
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodPost, "/chunked", strings.NewReader("12345"))
	request.ContentLength = -1
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("unknown-length body exceeded the limit: status=%d", recorder.Code)
	}
}

func TestRequestTimeoutLifecycle(t *testing.T) {
	for _, name := range []string{"deadline", "success", "already written", "health", "retired events", "parent cancellation"} {
		t.Run(name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(RequestTimeout(10 * time.Millisecond))
			var captured context.Context
			path := "/test"
			if name == "health" {
				path = "/livez"
			} else if name == "retired events" {
				path = retiredEventPath
			}
			engine.GET(path, func(c *gin.Context) {
				captured = c.Request.Context()
				switch name {
				case "deadline":
					<-captured.Done()
				case "already written":
					c.String(202, "accepted")
					<-captured.Done()
				case "retired events":
					if _, ok := captured.Deadline(); !ok {
						t.Fatal("retired event path bypassed request deadline")
					}
					c.Status(204)
				case "success":
					c.Status(204)
				case "health":
					if _, ok := captured.Deadline(); ok {
						t.Fatal("health inherited business deadline")
					}
					c.Status(204)
				case "parent cancellation":
					if captured.Err() != context.Canceled {
						t.Fatal("parent cancellation lost")
					}
					c.Status(204)
				}
			})
			request := httptest.NewRequest("GET", path, nil)
			if name == "parent cancellation" {
				ctx, cancel := context.WithCancel(request.Context())
				cancel()
				request = request.WithContext(ctx)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			want := 204
			if name == "deadline" {
				want = 504
			}
			if name == "already written" {
				want = 202
				if response.Body.String() != "accepted" {
					t.Fatal("response overwritten")
				}
			}
			if response.Code != want {
				t.Fatalf("status %d want %d", response.Code, want)
			}
			if name == "success" && captured.Err() != context.Canceled {
				t.Fatal("deadline resources retained")
			}
		})
	}
}
func TestSecurityHeadersTrustedTLS(t *testing.T) {
	for _, name := range []string{"http", "tls", "trusted proxy", "untrusted proxy", "spoofed client", "ambiguous proto"} {
		t.Run(name, func(t *testing.T) {
			engine := gin.New()
			engine.Use(SecurityHeaders([]string{"10.0.0.0/8"}))
			engine.GET("/", func(c *gin.Context) { c.Status(204) })
			request := httptest.NewRequest("GET", "/", nil)
			request.RemoteAddr = "192.0.2.1:1234"
			secure := false
			switch name {
			case "tls":
				request.TLS = &tls.ConnectionState{}
				secure = true
			case "trusted proxy":
				request.RemoteAddr = "10.1.2.3:1234"
				request.Header.Set("X-Forwarded-Proto", "https")
				secure = true
			case "untrusted proxy", "spoofed client":
				request.Header.Set("X-Forwarded-Proto", "https")
				request.Header.Set("X-Forwarded-For", "10.1.2.3")
			case "ambiguous proto":
				request.RemoteAddr = "10.1.2.3:1234"
				request.Header.Set("X-Forwarded-Proto", "https,http")
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, request)
			if (response.Header().Get("Strict-Transport-Security") != "") != secure {
				t.Fatal("untrusted TLS assertion")
			}
			for key, value := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "strict-origin-when-cross-origin", "Permissions-Policy": "camera=(), microphone=(), geolocation=()", "Content-Security-Policy": "frame-ancestors 'none'; object-src 'none'; base-uri 'self'"} {
				if response.Header().Get(key) != value {
					t.Fatalf("missing %s", key)
				}
			}
		})
	}
}
