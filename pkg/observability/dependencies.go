package observability

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"

	"github.com/redis/go-redis/v9"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"gorm.io/gorm"
)

type databasePlugin struct{ runtime *Runtime }

func (p databasePlugin) Name() string { return "knowledge-core-observability" }
func (p databasePlugin) Initialize(db *gorm.DB) error {
	type queryState struct {
		parent context.Context
		end    func(error)
	}
	system := db.Dialector.Name()
	if system == "postgres" {
		system = "postgresql"
	}
	before := func(operation string) func(*gorm.DB) {
		return func(tx *gorm.DB) {
			parent := tx.Statement.Context
			ctx, end := p.runtime.Start(parent, db.Dialector.Name()+"."+operation, trace.SpanKindClient, trace.WithAttributes(attribute.String("db.system.name", system), attribute.String("db.operation.name", operation)))
			tx.Statement.Context = ctx
			tx.InstanceSet("observability.query", queryState{parent, end})
		}
	}
	after := func(tx *gorm.DB) {
		if value, ok := tx.InstanceGet("observability.query"); ok {
			state := value.(queryState)
			state.end(tx.Error)
			tx.Statement.Context = state.parent
		}
	}
	if err := db.Callback().Create().Before("gorm:create").Register("observability:before", before("INSERT")); err != nil {
		return err
	}
	if err := db.Callback().Create().After("gorm:create").Register("observability:after", after); err != nil {
		return err
	}
	if err := db.Callback().Query().Before("gorm:query").Register("observability:before", before("SELECT")); err != nil {
		return err
	}
	if err := db.Callback().Query().After("gorm:query").Register("observability:after", after); err != nil {
		return err
	}
	if err := db.Callback().Update().Before("gorm:update").Register("observability:before", before("UPDATE")); err != nil {
		return err
	}
	if err := db.Callback().Update().After("gorm:update").Register("observability:after", after); err != nil {
		return err
	}
	if err := db.Callback().Delete().Before("gorm:delete").Register("observability:before", before("DELETE")); err != nil {
		return err
	}
	if err := db.Callback().Delete().After("gorm:delete").Register("observability:after", after); err != nil {
		return err
	}
	if err := db.Callback().Raw().Before("gorm:raw").Register("observability:before", before("EXECUTE")); err != nil {
		return err
	}
	if err := db.Callback().Raw().After("gorm:raw").Register("observability:after", after); err != nil {
		return err
	}
	if err := db.Callback().Row().Before("gorm:row").Register("observability:before", before("SELECT")); err != nil {
		return err
	}
	return db.Callback().Row().After("gorm:row").Register("observability:after", after)
}

// InstrumentDatabase registers parameter-free GORM callbacks; duplicate registration returns an error.
// InstrumentDatabase 注册不采集参数的 GORM 回调；重复注册返回错误。
func (r *Runtime) InstrumentDatabase(db *gorm.DB) error { return db.Use(databasePlugin{r}) }

type cacheHook struct{ runtime *Runtime }

func (h cacheHook) DialHook(next redis.DialHook) redis.DialHook {
	return func(ctx context.Context, network, addr string) (conn net.Conn, err error) {
		ctx, end := h.runtime.Start(ctx, "redis.connect", trace.SpanKindClient)
		defer func() { end(err) }()
		return next(ctx, network, addr)
	}
}
func (h cacheHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) (err error) {
		ctx, end := h.runtime.Start(ctx, "redis."+cmd.Name(), trace.SpanKindClient)
		defer func() { end(err) }()
		return next(ctx, cmd)
	}
}
func (h cacheHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) (err error) {
		ctx, end := h.runtime.Start(ctx, "redis.pipeline", trace.SpanKindClient, trace.WithAttributes(attribute.Int("command_count", len(cmds))))
		defer func() { end(err) }()
		return next(ctx, cmds)
	}
}

// InstrumentRedis adds client hooks that record command names without keys or arguments.
// InstrumentRedis 添加客户端 hook，只记录命令名称，不记录键或参数。
func (r *Runtime) InstrumentRedis(client *redis.Client) { client.AddHook(cacheHook{r}) }

type httpTransport struct {
	runtime *Runtime
	base    http.RoundTripper
}

// RoundTrip propagates W3C context without recording headers, query values or bodies.
// RoundTrip 传播 W3C 上下文，不记录请求头、查询值或正文。
func (t httpTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, end := t.runtime.Start(req.Context(), "HTTP "+req.Method, trace.SpanKindClient, trace.WithAttributes(attribute.String("server.address", req.URL.Hostname()), attribute.String("http.request.method", req.Method)))
	copy := req.Clone(ctx)
	Propagator.Inject(ctx, propagation.HeaderCarrier(copy.Header))
	response, err := t.base.RoundTrip(copy)
	if err != nil {
		end(err)
		return response, err
	}
	trace.SpanFromContext(ctx).SetAttributes(attribute.Int("http.response.status_code", response.StatusCode))
	var statusErr error
	if response.StatusCode >= 400 {
		statusErr = errors.New("HTTP dependency rejected request")
	}
	if response.Body == nil {
		end(statusErr)
	} else {
		response.Body = &observedBody{ReadCloser: response.Body, end: end, statusErr: statusErr}
	}
	return response, nil
}

// observedBody includes bounded response consumption in client duration without recording its content.
// observedBody 将受限响应读取计入客户端耗时，不记录内容。
type observedBody struct {
	io.ReadCloser
	once      sync.Once
	end       func(error)
	statusErr error
}

func (b *observedBody) finish(err error) { b.once.Do(func() { b.end(errors.Join(b.statusErr, err)) }) }
func (b *observedBody) Read(value []byte) (int, error) {
	n, err := b.ReadCloser.Read(value)
	if errors.Is(err, io.EOF) {
		b.finish(nil)
	} else if err != nil {
		b.finish(err)
	}
	return n, err
}
func (b *observedBody) Close() error { err := b.ReadCloser.Close(); b.finish(err); return err }

// HTTPTransport wraps base (the default transport if nil), propagating W3C context through response consumption.
// HTTPTransport 包装 base（nil 时使用默认传输），传播 W3C 并观测至响应读取结束。
func (r *Runtime) HTTPTransport(base http.RoundTripper) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	return httpTransport{r, base}
}
