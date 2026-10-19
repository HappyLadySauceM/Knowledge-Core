package observability_test

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"go.opentelemetry.io/otel/propagation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	logpb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	metricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	"google.golang.org/protobuf/proto"
)

func certificatePEM(raw []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw})
}

// TestOTLPExportsAllSignals verifies real HTTP protobuf requests, resources and context correlation.
// TestOTLPExportsAllSignals 验证真实 HTTP protobuf 请求、资源信息与上下文关联。
func TestOTLPExportsAllSignals(t *testing.T) {
	var mu sync.Mutex
	data := map[string][]byte{}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("OTLP authentication header missing")
		}
		if r.Header.Get("Content-Type") != "application/x-protobuf" {
			t.Error("not protobuf")
		}
		body, e := io.ReadAll(r.Body)
		if e != nil {
			t.Error(e)
		}
		mu.Lock()
		data[r.URL.Path] = body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	defer server.Close()
	cert := server.Certificate()
	pemFile := filepath.Join(t.TempDir(), "ca.pem")
	if e := os.WriteFile(pemFile, certificatePEM(cert.Raw), 0600); e != nil {
		t.Fatal(e)
	}
	t.Setenv("KNOWLEDGE_CORE_OBSERVABILITY_OTLP_HEADERS", "Authorization=Bearer%20test")
	r, e := observability.New(context.Background(), observability.Config{Enabled: true, ServiceName: "test-api", Environment: "test", Endpoint: server.URL + "/otlp", CAFile: pemFile, SampleRatio: 1}, "test-version")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = r.Shutdown(ctx)
	})
	ctx := observability.WithRequestID(context.Background(), "request-test")
	ctx, end := r.Scope("identity").Start(ctx, "Login")
	id, spanID := observability.IDs(ctx)
	if len(id) != 32 || len(spanID) != 16 {
		t.Fatal("invalid generated identifiers")
	}
	source := observability.Capture(ctx)
	worker, workerEnd := r.StartDelivery(context.Background(), source)
	if wID, _ := observability.IDs(worker); wID == id {
		t.Fatal("worker reused producer trace instead of linking")
	}
	var output bytes.Buffer
	local, _, e := logging.New("info", &output)
	if e != nil {
		t.Fatal(e)
	}
	log := logging.Correlate(local, r.Logs)
	log.InfoContext(worker, "delivery accepted")
	r.Metrics().BeginHTTP(ctx)
	r.Metrics().EndHTTP(ctx, "POST", "/login", 200, time.Millisecond)
	r.Metrics().Delivery(worker, "success")
	r.Metrics().Snapshot(observability.NotificationSnapshot{Pending: 2, RefreshedAt: time.Now()})
	workerEnd(nil)
	end(errors.New("token=secret must not be exported"))
	flush, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if e := r.ForceFlush(flush); e != nil {
		t.Fatal(e)
	}
	mu.Lock()
	defer mu.Unlock()
	traces := new(tracepb.ExportTraceServiceRequest)
	if e := proto.Unmarshal(data["/otlp/v1/traces"], traces); e != nil {
		t.Fatal(e)
	}
	metrics := new(metricpb.ExportMetricsServiceRequest)
	if e := proto.Unmarshal(data["/otlp/v1/metrics"], metrics); e != nil {
		t.Fatal(e)
	}
	logs := new(logpb.ExportLogsServiceRequest)
	if e := proto.Unmarshal(data["/otlp/v1/logs"], logs); e != nil {
		t.Fatal(e)
	}
	if len(traces.ResourceSpans) == 0 || len(metrics.ResourceMetrics) == 0 || len(logs.ResourceLogs) == 0 {
		t.Fatal("missing signal")
	}
	linked := false
	for _, rs := range traces.ResourceSpans {
		for _, scope := range rs.ScopeSpans {
			for _, s := range scope.Spans {
				if len(s.Links) > 0 && hex.EncodeToString(s.Links[0].TraceId) == id {
					linked = true
				}
			}
		}
	}
	if !linked {
		t.Fatal("durable producer link missing")
	}
	if !strings.Contains(output.String(), `"source_trace_id":"`+id+`"`) || !strings.Contains(output.String(), `"request_id":"request-test"`) {
		t.Fatal("local log correlation missing")
	}
	for path, body := range data {
		if strings.Contains(string(body), "secret") {
			t.Fatal("sensitive error leaked", path)
		}
	}
	nativeCorrelation := false
	for _, resource := range logs.ResourceLogs {
		for _, scope := range resource.ScopeLogs {
			for _, record := range scope.LogRecords {
				if len(record.TraceId) == 16 && len(record.SpanId) == 8 {
					nativeCorrelation = true
					for _, kv := range record.Attributes {
						if kv.Key == "trace_id" && kv.Value.GetStringValue() != hex.EncodeToString(record.TraceId) {
							t.Fatal("native and structured trace identity differ")
						}
					}
				}
			}
		}
	}
	if !nativeCorrelation {
		t.Fatal("OTLP logs lack native trace/span fields")
	}
	exemplarFound := false
	for _, resource := range metrics.ResourceMetrics {
		for _, scope := range resource.ScopeMetrics {
			for _, metric := range scope.Metrics {
				for _, point := range metric.GetHistogram().GetDataPoints() {
					for _, sample := range point.Exemplars {
						if hex.EncodeToString(sample.TraceId) == id {
							exemplarFound = true
						}
					}
					for _, attr := range point.Attributes {
						if strings.Contains(attr.Key, "id") {
							t.Fatal("identifier in histogram dimensions")
						}
					}
				}
			}
		}
	}
	if !exemplarFound {
		t.Fatal("HTTP duration exemplar missing")
	}
	resources := []map[string]string{}
	for _, list := range []struct {
		kind  string
		attrs []*commonpb.KeyValue
	}{
		{"trace", traces.ResourceSpans[0].Resource.Attributes},
		{"metric", metrics.ResourceMetrics[0].Resource.Attributes},
		{"log", logs.ResourceLogs[0].Resource.Attributes},
	} {
		values := map[string]string{}
		for _, kv := range list.attrs {
			values[kv.Key] = kv.Value.GetStringValue()
		}
		if values["service.name"] != "test-api" || values["service.version"] != "test-version" || values["deployment.environment.name"] != "test" || values["service.instance.id"] == "" {
			t.Fatal("resource fields missing", list.kind, values)
		}
		resources = append(resources, values)
	}
	if resources[0]["service.instance.id"] != resources[1]["service.instance.id"] || resources[1]["service.instance.id"] != resources[2]["service.instance.id"] {
		t.Fatal("signals have different instance identities")
	}

	for _, rm := range metrics.ResourceMetrics {
		for _, scope := range rm.ScopeMetrics {
			for _, m := range scope.Metrics {
				for _, p := range m.GetSum().GetDataPoints() {
					for _, kv := range p.Attributes {
						if strings.Contains(kv.Key, "id") {
							t.Fatal("identifier in metric labels")
						}
					}
				}
			}
		}
	}
}

func TestHTTPPropagationDoesNotRecordSensitiveURLOrHeaders(t *testing.T) {
	var header string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { header = r.Header.Get("traceparent"); w.WriteHeader(204) }))
	defer server.Close()
	r, e := observability.New(context.Background(), observability.Config{}, "test")
	if e != nil {
		t.Fatal(e)
	}
	defer r.Shutdown(context.Background())
	_ = r.Traces.Shutdown(context.Background())
	spans := tracetest.NewSpanRecorder()
	r.Traces = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	ctx, end := r.Scope("test").Start(context.Background(), "request")
	defer end(nil)
	id, _ := observability.IDs(ctx)
	req, e := http.NewRequestWithContext(ctx, "GET", server.URL+"?token=secret", nil)
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Authorization", "secret")
	resp, e := (&http.Client{Transport: r.HTTPTransport(nil)}).Do(req)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	parent := observability.Propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": header})
	if trace.SpanContextFromContext(parent).TraceID().String() != id {
		t.Fatal("W3C propagation failed")
	}
	for _, span := range spans.Ended() {
		for _, attr := range span.Attributes() {
			if strings.Contains(attr.Value.AsString(), "secret") {
				t.Fatal("sensitive request data recorded")
			}
		}
	}
	if len(spans.Ended()) != 1 || spans.Ended()[0].SpanKind() != trace.SpanKindClient {
		t.Fatal("HTTP client span missing")
	}
}

// TestUnavailableCollectorDoesNotBlockProducers exercises both bounded queues against a stalled receiver.
// TestUnavailableCollectorDoesNotBlockProducers 对阻塞接收器验证两类有界队列不会阻塞生产者。
func TestUnavailableCollectorDoesNotBlockProducers(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
		w.WriteHeader(503)
	}))
	defer server.Close()
	r, e := observability.New(context.Background(), observability.Config{Enabled: true, ServiceName: "test", Environment: "test", Endpoint: server.URL, SampleRatio: 1}, "test")
	if e != nil {
		t.Fatal(e)
	}
	local, _, _ := logging.New("info", io.Discard)
	log := logging.Correlate(local, r.Logs)
	observability.InstallDiagnostics(local)
	start := time.Now()
	for range 6000 {
		ctx, end := r.Scope("test").Start(context.Background(), "operation")
		log.InfoContext(ctx, "completed")
		end(nil)
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("telemetry producer blocked")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	if e := r.ForceFlush(ctx); e == nil {
		t.Fatal("stalled collector appeared flushed")
	}
	cancel()
	close(release)
	ctx, cancel = context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = r.Shutdown(ctx)
}

func TestConfigRejectsInsecureOrInvalidEndpoints(t *testing.T) {
	for _, endpoint := range []string{"", "http://example.com", "https://user:secret@example.com", "https://example.com?secret=value"} {
		c := observability.Config{Enabled: true, ServiceName: "test", Environment: "test", SampleRatio: 1, Endpoint: endpoint}
		if c.Validate() == nil {
			t.Fatal("invalid endpoint accepted", endpoint)
		}
	}
}

// TestSamplingRespectsRemoteParents checks SDK parent decisions at both root sampling extremes.
// TestSamplingRespectsRemoteParents 验证根采样率两端的 SDK 父级采样决定。
func TestSamplingRespectsRemoteParents(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer server.Close()
	for _, ratio := range []float64{0, 1} {
		runtime, err := observability.New(context.Background(), observability.Config{Enabled: true, ServiceName: "test", Environment: "test", Endpoint: server.URL, SampleRatio: ratio}, "test")
		if err != nil {
			t.Fatal(err)
		}
		ctx, end := runtime.Scope("test").Start(context.Background(), "root")
		if trace.SpanContextFromContext(ctx).IsSampled() != (ratio == 1) {
			t.Fatal("root sampling wrong")
		}
		end(nil)
		for _, flag := range []string{"00", "01"} {
			parent := observability.Propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-" + flag})
			child, finish := runtime.Scope("test").Start(parent, "child")
			if trace.SpanContextFromContext(child).IsSampled() != (flag == "01") {
				t.Fatal("parent sampling ignored")
			}
			finish(nil)
		}
		deadline, cancel := context.WithTimeout(context.Background(), time.Second)
		if err := runtime.Shutdown(deadline); err != nil {
			t.Fatal(err)
		}
		cancel()
	}
}

// TestInvalidSecretMaterialFailsSafely rejects invalid TLS and authentication material before exporting.
// TestInvalidSecretMaterialFailsSafely 在导出之前安全拒绝无效 TLS 与鉴权材料。
func TestInvalidSecretMaterialFailsSafely(t *testing.T) {
	base := observability.Config{Enabled: true, ServiceName: "test", Environment: "test", Endpoint: "https://collector.example.com", SampleRatio: 1}
	for _, mode := range []string{"ca", "client", "header"} {
		config := base
		t.Run(mode, func(t *testing.T) {
			switch mode {
			case "ca":
				config.CAFile = filepath.Join(t.TempDir(), "missing-secret.pem")
			case "client":
				config.CertFile = "missing-secret-cert"
				config.KeyFile = "missing-secret-key"
			case "header":
				t.Setenv("KNOWLEDGE_CORE_OBSERVABILITY_OTLP_HEADERS", "Authorization=secret%0D%0Aheader")
			}
			_, err := observability.New(context.Background(), config, "test")
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("invalid secret accepted or exposed: %v", err)
			}
		})
	}
}

// TestRedisSpansExcludeArguments checks real hooks against a dedicated Redis test instance.
// TestRedisSpansExcludeArguments 使用专用 Redis 测试实例验证真实 hook 不记录参数。
func TestRedisSpansExcludeArguments(t *testing.T) {
	address := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
	if address == "" {
		t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to a dedicated Redis test instance")
	}
	runtime, err := observability.New(context.Background(), observability.Config{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	_ = runtime.Traces.Shutdown(context.Background())
	spans := tracetest.NewSpanRecorder()
	runtime.Traces = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	defer runtime.Shutdown(context.Background())
	client := redis.NewClient(&redis.Options{Addr: address})
	defer client.Close()
	runtime.InstrumentRedis(client)
	ctx, end := runtime.Scope("identity").Start(context.Background(), "test")
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := client.Set(ctx, "kc-observation-secret-key", "secret-token-value", time.Second).Err(); err != nil {
		t.Fatal(err)
	}
	if err := client.Del(ctx, "kc-observation-secret-key").Err(); err != nil {
		t.Fatal(err)
	}
	end(nil)
	found := false
	for _, span := range spans.Ended() {
		if span.Name() == "redis.set" {
			found = true
			if !span.Parent().IsValid() || span.SpanKind() != trace.SpanKindClient {
				t.Fatal("Redis not connected to parent")
			}
		}
		if strings.Contains(span.Name(), "secret") {
			t.Fatal("Redis span exposes arguments")
		}
		for _, attr := range span.Attributes() {
			if strings.Contains(attr.Value.AsString(), "secret") {
				t.Fatal("Redis attributes expose arguments")
			}
		}
	}
	if !found {
		t.Fatal("Redis command span missing")
	}
}

// TestTemporaryStoreMetrics verifies exported operation outcomes and memory-only capacity without sensitive dimensions.
// TestTemporaryStoreMetrics 验证实际导出的操作结果及仅内存容量指标，并检查不存在敏感维度。
func TestTemporaryStoreMetrics(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			ctx := context.Background()
			reader := sdkmetric.NewManualReader()
			provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
			defer provider.Shutdown(ctx)
			runtime := &observability.Runtime{Meters: provider}
			var raw ephemeral.Store = ephemeral.NewMemory(2)
			prefix := "sensitive-state@example.com:192.0.2.1:private-token:" + time.Now().Format("150405.000000000")
			if backend == "redis" {
				addr := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
				if addr == "" {
					t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to a disposable Redis instance")
				}
				raw = ephemeral.NewRedis(redis.NewClient(&redis.Options{Addr: addr, ContextTimeoutEnabled: true, MaxRetries: -1}))
				t.Cleanup(func() {
					cleanup := redis.NewClient(&redis.Options{Addr: addr, MaxRetries: -1})
					defer cleanup.Close()
					cleanupCtx, cancel := context.WithTimeout(ctx, time.Second)
					defer cancel()
					if err := cleanup.Del(cleanupCtx, prefix+"counter", prefix+"value").Err(); err != nil {
						t.Error(err)
					}
				})
			}
			store, err := runtime.InstrumentEphemeral(raw)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			if err := store.Set(ctx, prefix, "private-value", time.Minute); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Take(ctx, prefix); err != nil {
				t.Fatal(err)
			}
			if _, err := store.Take(ctx, prefix); !errors.Is(err, ephemeral.ErrMissing) {
				t.Fatal(err)
			}
			rules := []ephemeral.Counter{{Key: prefix + "counter", Limit: 1, Window: time.Minute}}
			if allowed, err := store.Allow(ctx, rules); err != nil || !allowed {
				t.Fatal(allowed, err)
			}
			if allowed, err := store.Allow(ctx, rules); err != nil || allowed {
				t.Fatal(allowed, err)
			}
			if _, err := store.Take(ctx, rules[0].Key); !errors.Is(err, ephemeral.ErrType) {
				t.Fatal(err)
			}
			if err := store.Set(ctx, prefix, "private-value", 0); !errors.Is(err, ephemeral.ErrInvalid) {
				t.Fatal(err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if err := store.Set(canceled, prefix, "private-value", time.Minute); !errors.Is(err, context.Canceled) {
				t.Fatal(err)
			}
			if err := store.Set(ctx, prefix+"value", "private-value", time.Minute); err != nil {
				t.Fatal(err)
			}
			if backend == "memory" {
				if err := store.Set(ctx, prefix+"overflow", "private-value", time.Minute); !errors.Is(err, ephemeral.ErrCapacity) {
					t.Fatal(err)
				}
			} else {
				// Inject an explicit backend failure, not a platform-dependent dial timeout classified as cancellation.
				// 注入明确后端失败，避免平台相关的拨号超时被合法归类为取消。
				failed, err := runtime.InstrumentEphemeral(ephemeral.NewRedis(redis.NewClient(&redis.Options{Addr: "unused-test-backend", MaxRetries: -1, Dialer: func(context.Context, string, string) (net.Conn, error) {
					return nil, errors.New("injected Redis backend failure")
				}})))
				if err != nil {
					t.Fatal(err)
				}
				defer failed.Close()
				if allowed, err := failed.Allow(ctx, rules); err == nil || allowed {
					t.Fatal("backend failure admitted request", allowed, err)
				}
			}
			var data metricdata.ResourceMetrics
			if err := reader.Collect(ctx, &data); err != nil {
				t.Fatal(err)
			}
			outcomes := map[string]int64{}
			gauges := map[string]int64{}
			for _, scope := range data.ScopeMetrics {
				for _, m := range scope.Metrics {
					switch aggregation := m.Data.(type) {
					case metricdata.Sum[int64]:
						for _, point := range aggregation.DataPoints {
							for _, attr := range point.Attributes.ToSlice() {
								switch string(attr.Key) {
								case "backend", "operation", "outcome":
								default:
									t.Fatal("unexpected temporary state dimension", attr.Key)
								}
								if strings.Contains(attr.Value.AsString(), "private") || strings.Contains(attr.Value.AsString(), "192.0.2.1") || strings.Contains(attr.Value.AsString(), "@") {
									t.Fatal("sensitive attribute exported")
								}
							}
							b, _ := point.Attributes.Value("backend")
							if b.AsString() != backend {
								t.Fatal("backend attribute missing")
							}
							outcome, _ := point.Attributes.Value("outcome")
							outcomes[outcome.AsString()] += point.Value
						}
					case metricdata.Gauge[int64]:
						for _, point := range aggregation.DataPoints {
							gauges[m.Name] = point.Value
						}
					}
				}
			}
			for _, outcome := range []string{"success", "missing", "denied", "type_mismatch", "invalid", "canceled"} {
				if outcomes[outcome] == 0 {
					t.Fatal("operation outcome absent", outcome)
				}
			}
			if backend == "memory" {
				if outcomes["capacity"] != 1 || gauges["knowledge_core_temporary_state_capacity"] != 2 || gauges["knowledge_core_temporary_state_entries"] != 2 {
					t.Fatal("memory capacity facts missing", outcomes, gauges)
				}
			} else if len(gauges) != 0 || outcomes["failure"] != 1 {
				t.Fatal("Redis failure or unknown-capacity metric mismatch", gauges, outcomes)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if err := store.Ping(ctx); !errors.Is(err, ephemeral.ErrClosed) {
				t.Fatal(err)
			}
			if err := reader.Collect(ctx, &data); err != nil {
				t.Fatal(err)
			}
			for _, scope := range data.ScopeMetrics {
				for _, m := range scope.Metrics {
					if gauge, ok := m.Data.(metricdata.Gauge[int64]); ok && len(gauge.DataPoints) != 0 {
						t.Fatal("closed store callback retained")
					}
				}
			}
		})
	}
}
