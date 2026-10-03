package middleware

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceapi "go.opentelemetry.io/otel/trace"
)

// TestHTTPTraceAndLogCorrelation covers W3C propagation and exceptional request paths.
// TestHTTPTraceAndLogCorrelation 覆盖 W3C 传播与请求异常路径。
func TestHTTPTraceAndLogCorrelation(t *testing.T) {
	const remoteID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const remoteSpan = "00f067aa0ba902b7"
	for _, tc := range []struct {
		name, parent, path string
		status             int
		canceled           bool
	}{
		{"valid", "00-" + remoteID + "-" + remoteSpan + "-01", "/ok", 200, false},
		{"missing", "", "/ok", 200, false},
		{"invalid", "00-00000000000000000000000000000000-" + remoteSpan + "-01", "/ok", 200, false},
		{"denied", "", "/denied", 403, false},
		{"panic", "", "/panic", 500, false},
		{"timeout", "", "/timeout", 504, false},
		{"canceled", "", "/ok", 200, true},
		{"unmatched", "", "/unknown-private-value", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runtime, err := observability.New(context.Background(), observability.Config{}, "test")
			if err != nil {
				t.Fatal(err)
			}
			_ = runtime.Traces.Shutdown(context.Background())
			recorder := tracetest.NewSpanRecorder()
			runtime.Traces = trace.NewTracerProvider(trace.WithSpanProcessor(recorder))
			defer runtime.Shutdown(context.Background())
			var output bytes.Buffer
			local, _, err := logging.New("info", &output)
			if err != nil {
				t.Fatal(err)
			}
			log := logging.Correlate(local, runtime.Logs)
			engine := gin.New()
			engine.Use(RequestID(), ObserveHTTP(runtime), AccessLog(log), Recover(log))
			engine.GET("/ok", func(c *gin.Context) {
				ctx, end := runtime.Scope("identity").Start(c.Request.Context(), "test")
				log.InfoContext(ctx, "use case finished")
				end(nil)
				c.Status(200)
			})
			engine.GET("/denied", func(c *gin.Context) {
				log.WarnContext(c.Request.Context(), "permission denied")
				c.AbortWithStatus(403)
			})
			engine.GET("/panic", func(c *gin.Context) { panic("secret-panic-value") })
			engine.GET("/timeout", func(c *gin.Context) {
				ctx, cancel := context.WithTimeout(c.Request.Context(), time.Nanosecond)
				defer cancel()
				<-ctx.Done()
				log.ErrorContext(ctx, "request deadline exceeded")
				c.Status(504)
			})
			req := httptest.NewRequest("GET", tc.path+"?token=secret-query", nil)
			req.Header.Set("traceparent", tc.parent)
			req.Header.Set("tracestate", "vendor=value")
			req.Header.Set("baggage", "password=secret-baggage")
			req.Header.Set("Cookie", "secret-cookie")
			req.Header.Set("X-Request-ID", "safe-request")
			if tc.canceled {
				ctx, cancel := context.WithCancel(req.Context())
				cancel()
				req = req.WithContext(ctx)
			}
			response := httptest.NewRecorder()
			engine.ServeHTTP(response, req)
			id := response.Header().Get("X-Trace-ID")
			if response.Code != tc.status || len(id) != 32 || response.Header().Get("X-Request-ID") != "safe-request" {
				t.Fatalf("unexpected response: %d %v", response.Code, response.Header())
			}
			if tc.name == "valid" && id != remoteID {
				t.Fatal("valid W3C parent not continued")
			}
			if tc.name != "valid" && id == remoteID {
				t.Fatal("invalid parent was accepted")
			}
			var server trace.ReadOnlySpan
			for _, span := range recorder.Ended() {
				if span.SpanKind() == traceapi.SpanKindServer {
					server = span
				}
			}
			if server == nil {
				t.Fatal("server span missing")
			}
			if tc.name == "valid" && (server.Parent().SpanID().String() != remoteSpan || server.SpanContext().TraceState().String() != "vendor=value") {
				t.Fatal("parent or tracestate lost")
			}
			for _, span := range recorder.Ended() {
				if span.Name() == "identity.test" && span.Parent().SpanID() != server.SpanContext().SpanID() {
					t.Fatal("use case not a child of server span")
				}
				for _, attr := range span.Attributes() {
					if strings.Contains(attr.Value.AsString(), "secret") {
						t.Fatal("secret in span attributes")
					}
				}
			}
			decoder := json.NewDecoder(&output)
			for decoder.More() {
				var record map[string]any
				if err := decoder.Decode(&record); err != nil {
					t.Fatal(err)
				}
				if record["trace_id"] != id || record["request_id"] != "safe-request" || len(record["span_id"].(string)) != 16 {
					t.Fatalf("log correlation missing: %v", record)
				}
			}
			if strings.Contains(output.String(), "secret-") {
				t.Fatal("secret in logs")
			}
		})
	}
}

// TestUnsampledParentKeepsTraceIdentity checks parent-based sampling without breaking correlation.
// TestUnsampledParentKeepsTraceIdentity 验证遵循未采样父级仍保留关联标识。
func TestUnsampledParentKeepsTraceIdentity(t *testing.T) {
	r, err := observability.New(context.Background(), observability.Config{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer r.Shutdown(context.Background())
	engine := gin.New()
	engine.Use(RequestID(), ObserveHTTP(r))
	engine.GET("/", func(c *gin.Context) {
		if traceapi.SpanContextFromContext(c.Request.Context()).IsSampled() {
			t.Error("unsampled parent became sampled")
		}
		c.Status(http.StatusOK)
	})
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("traceparent", "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-00")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, req)
	if response.Header().Get("X-Trace-ID") != "4bf92f3577b34da6a3ce929d0e0e4736" {
		t.Fatal("unsampled trace identity lost")
	}
}
