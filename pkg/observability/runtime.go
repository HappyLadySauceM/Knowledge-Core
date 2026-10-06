package observability

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	logapi "go.opentelemetry.io/otel/log"
	lognoop "go.opentelemetry.io/otel/log/noop"
	metricapi "go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var Propagator = propagation.TraceContext{}

// Runtime owns isolated SDK providers and their lifecycle.
// Runtime 管理独立的 SDK provider 及生命周期。
type Runtime struct {
	Traces        *sdktrace.TracerProvider
	Logs          logapi.LoggerProvider
	Meters        metricapi.MeterProvider
	logProvider   *sdklog.LoggerProvider
	meterProvider *sdkmetric.MeterProvider
	metrics       *Metrics
}

// New creates isolated providers; asynchronous export never gates business readiness.
// New 创建独立 provider；异步导出不影响业务就绪。
// Parameters are the startup context, resolved settings and build version. Returns providers or a safe configuration error.
// 参数为启动上下文、已解析配置与构建版本；返回 provider 或安全的配置错误。
// Example: runtime, err := observability.New(ctx, observability.Config{}, "development")
// 示例：runtime, err := observability.New(ctx, observability.Config{}, "development")
func New(ctx context.Context, c Config, version string) (r *Runtime, err error) {
	if ctx == nil {
		return nil, errors.New("telemetry context is required")
	}
	if err = c.Validate(); err != nil {
		return nil, err
	}
	r = &Runtime{Logs: lognoop.NewLoggerProvider(), Meters: metricnoop.NewMeterProvider()}
	sampler := sdktrace.NeverSample()
	if c.Enabled {
		sampler = sdktrace.ParentBased(sdktrace.TraceIDRatioBased(c.SampleRatio))
	}
	defer func() {
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			err = errors.Join(err, r.Shutdown(cleanup))
		}
	}()
	if !c.Enabled {
		r.Traces = sdktrace.NewTracerProvider(sdktrace.WithSampler(sampler))
		r.metrics, err = NewMetrics(r.Meters)
		return
	}
	instance, operationErr := cryptoutil.NewID()
	if operationErr != nil {
		return r, operationErr
	}
	res := resource.NewSchemaless(attribute.String("service.name", c.ServiceName), attribute.String("service.version", version), attribute.String("deployment.environment.name", c.Environment), attribute.String("service.instance.id", instance))
	secure := &tls.Config{MinVersion: tls.VersionTLS12}
	if c.CAFile != "" {
		pem, operationErr := os.ReadFile(c.CAFile)
		if operationErr != nil {
			return r, errors.New("read OTLP CA file")
		}
		roots, operationErr := x509.SystemCertPool()
		if operationErr != nil {
			roots = x509.NewCertPool()
		}
		if !roots.AppendCertsFromPEM(pem) {
			return r, errors.New("invalid OTLP CA certificate")
		}
		secure.RootCAs = roots
	}
	if c.CertFile != "" {
		cert, operationErr := tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
		if operationErr != nil {
			return r, errors.New("invalid OTLP client certificate")
		}
		secure.Certificates = []tls.Certificate{cert}
	}
	headers := map[string]string{}
	if raw := os.Getenv("KNOWLEDGE_CORE_OBSERVABILITY_OTLP_HEADERS"); raw != "" {
		for _, pair := range strings.Split(raw, ",") {
			k, v, ok := strings.Cut(pair, "=")
			decoded, operationErr := url.QueryUnescape(v)
			if !ok || operationErr != nil || strings.TrimSpace(k) == "" || strings.ContainsAny(k+decoded, "\r\n") {
				return r, errors.New("invalid OTLP authentication headers")
			}
			headers[strings.TrimSpace(k)] = decoded
		}
	}
	base := strings.TrimRight(c.Endpoint, "/")
	to := []otlptracehttp.Option{otlptracehttp.WithEndpointURL(base + "/v1/traces"), otlptracehttp.WithHeaders(headers), otlptracehttp.WithTimeout(5 * time.Second)}
	mo := []otlpmetrichttp.Option{otlpmetrichttp.WithEndpointURL(base + "/v1/metrics"), otlpmetrichttp.WithHeaders(headers), otlpmetrichttp.WithTimeout(5 * time.Second)}
	lo := []otlploghttp.Option{otlploghttp.WithEndpointURL(base + "/v1/logs"), otlploghttp.WithHeaders(headers), otlploghttp.WithTimeout(5 * time.Second)}
	if strings.HasPrefix(base, "http://") {
		to = append(to, otlptracehttp.WithInsecure())
		mo = append(mo, otlpmetrichttp.WithInsecure())
		lo = append(lo, otlploghttp.WithInsecure())
	} else {
		to = append(to, otlptracehttp.WithTLSClientConfig(secure))
		mo = append(mo, otlpmetrichttp.WithTLSClientConfig(secure))
		lo = append(lo, otlploghttp.WithTLSClientConfig(secure))
	}
	te, operationErr := otlptracehttp.New(ctx, to...)
	if operationErr != nil {
		return r, operationErr
	}
	r.Traces = sdktrace.NewTracerProvider(sdktrace.WithResource(res), sdktrace.WithSampler(sampler), sdktrace.WithBatcher(te, sdktrace.WithMaxQueueSize(2048), sdktrace.WithMaxExportBatchSize(512), sdktrace.WithBatchTimeout(5*time.Second), sdktrace.WithExportTimeout(5*time.Second)))
	me, operationErr := otlpmetrichttp.New(ctx, mo...)
	if operationErr != nil {
		return r, operationErr
	}
	r.meterProvider = sdkmetric.NewMeterProvider(sdkmetric.WithExemplarFilter(exemplar.TraceBasedFilter), sdkmetric.WithResource(res), sdkmetric.WithReader(sdkmetric.NewPeriodicReader(me, sdkmetric.WithInterval(15*time.Second), sdkmetric.WithTimeout(5*time.Second))))
	r.Meters = r.meterProvider
	le, operationErr := otlploghttp.New(ctx, lo...)
	if operationErr != nil {
		return r, operationErr
	}
	r.logProvider = sdklog.NewLoggerProvider(sdklog.WithResource(res), sdklog.WithProcessor(sdklog.NewBatchProcessor(le, sdklog.WithMaxQueueSize(2048), sdklog.WithExportMaxBatchSize(512), sdklog.WithExportInterval(5*time.Second), sdklog.WithExportTimeout(5*time.Second))))
	r.Logs = r.logProvider
	r.metrics, err = NewMetrics(r.Meters)
	return
}

// Shutdown flushes all signals concurrently under the caller's bounded shutdown deadline.
// Shutdown 在调用方限定的停机期限内并行刷新并关闭所有信号。
func (r *Runtime) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	var operations []func(context.Context) error
	if r.Traces != nil {
		operations = append(operations, r.Traces.Shutdown)
	}
	if r.meterProvider != nil {
		operations = append(operations, r.meterProvider.Shutdown)
	}
	if r.logProvider != nil {
		operations = append(operations, r.logProvider.Shutdown)
	}
	return runSignals(ctx, operations)
}

// ForceFlush exports buffered signals without consuming another signal's entire deadline.
// ForceFlush 导出缓存信号，避免某一信号独占全部期限。
func (r *Runtime) ForceFlush(ctx context.Context) error {
	var operations []func(context.Context) error
	if r.Traces != nil {
		operations = append(operations, r.Traces.ForceFlush)
	}
	if r.meterProvider != nil {
		operations = append(operations, r.meterProvider.ForceFlush)
	}
	if r.logProvider != nil {
		operations = append(operations, r.logProvider.ForceFlush)
	}
	return runSignals(ctx, operations)
}
func runSignals(ctx context.Context, operations []func(context.Context) error) error {
	var workers sync.WaitGroup
	results := make(chan error, len(operations))
	for _, operation := range operations {
		workers.Go(func() { results <- operation(ctx) })
	}
	workers.Wait()
	close(results)
	var failures []error
	for err := range results {
		failures = append(failures, err)
	}
	return errors.Join(failures...)
}

// Metrics returns the shared, bounded-dimension instruments.
// Metrics 返回共享的有限维度指标。
func (r *Runtime) Metrics() *Metrics { return r.metrics }

// Scope implements standard-library tracing ports for one application or dependency.
// Scope 为应用或依赖实现只含标准库类型的追踪端口。
type Scope struct {
	runtime *Runtime
	name    string
	kind    trace.SpanKind
}

// Scope binds a stable application name; Start creates internal use-case spans.
// Scope 绑定固定应用名称；Start 创建用例内部追踪。
func (r *Runtime) Scope(name string) *Scope { return &Scope{r, name, trace.SpanKindInternal} }

// ClientScope instruments external dependencies using standard-library ports.
// ClientScope 使用标准库端口观测外部依赖。
func (r *Runtime) ClientScope(name string) *Scope { return &Scope{r, name, trace.SpanKindClient} }

// Start implements application ports without exposing SDK types to use cases.
// Start 实现应用端口，不向用例暴露 SDK 类型。
func (s *Scope) Start(ctx context.Context, op string) (context.Context, func(error)) {
	return s.runtime.Start(ctx, s.name+"."+op, s.kind)
}

// Start creates a span and returns its context and completion callback; errors expose only their type.
// Start 创建 span，返回上下文和结束回调；错误仅暴露类型。
func (r *Runtime) Start(ctx context.Context, name string, kind trace.SpanKind, opts ...trace.SpanStartOption) (context.Context, func(error)) {
	opts = append(opts, trace.WithSpanKind(kind))
	ctx, span := r.Traces.Tracer("knowledge-core").Start(ctx, name, opts...)
	return ctx, func(err error) {
		if err != nil {
			span.SetAttributes(attribute.String("error.type", fmt.Sprintf("%T", err)))
			span.SetStatus(codes.Error, "operation failed")
		}
		span.End()
	}
}
