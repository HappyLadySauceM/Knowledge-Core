package logging

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
)

// TestCorrelatedLoggerRetainsHotLevelAndCanceledContext checks contextual fields after cancellation and level changes.
// TestCorrelatedLoggerRetainsHotLevelAndCanceledContext 验证取消和级别变更后仍保留上下文字段。
func TestCorrelatedLoggerRetainsHotLevelAndCanceledContext(t *testing.T) {
	runtime, err := observability.New(context.Background(), observability.Config{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Shutdown(context.Background())
	var output bytes.Buffer
	local, levels, err := New("info", &output)
	if err != nil {
		t.Fatal(err)
	}
	log := Correlate(local, runtime.Logs).With("component", "worker")
	ctx, end := runtime.Scope("test").Start(observability.WithRequestID(context.Background(), "request"), "operation")
	defer end(nil)
	id, _ := observability.IDs(ctx)
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	log.DebugContext(ctx, "hidden")
	if output.Len() != 0 {
		t.Fatal("bridge ignored minimum level")
	}
	if err := SetLevel(levels, "debug"); err != nil {
		t.Fatal(err)
	}
	log.DebugContext(context.WithoutCancel(ctx), "cleanup finished")
	if !strings.Contains(output.String(), `"trace_id":"`+id+`"`) || !strings.Contains(output.String(), `"request_id":"request"`) || !strings.Contains(output.String(), `"component":"worker"`) {
		t.Fatal("canceled-context correlation lost")
	}
}
