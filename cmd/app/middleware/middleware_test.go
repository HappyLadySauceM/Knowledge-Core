package middleware

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
	probeResponse := httptest.NewRecorder()
	engine.ServeHTTP(probeResponse, httptest.NewRequest(http.MethodGet, "/livez", nil))
	close(release)
	<-firstDone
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
