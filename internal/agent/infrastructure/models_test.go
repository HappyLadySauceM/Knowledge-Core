package infrastructure

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"github.com/cloudwego/eino/schema"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCredentialsBindPurposeResourceAndVersion(t *testing.T) {
	keys, e := NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	v, e := keys.Seal("org", "connection", "secret-token")
	if e != nil || strings.Contains(v, "secret-token") {
		t.Fatal(e, v)
	}
	got, e := keys.Open("org", "connection", v)
	if e != nil || got != "secret-token" {
		t.Fatal(e)
	}
	for _, pair := range [][2]string{{"other", "connection"}, {"org", "other"}} {
		if _, e = keys.Open(pair[0], pair[1], v); e == nil {
			t.Fatal("credential moved across resource")
		}
	}
	if _, e = keys.Open("org", "connection", "v9."+strings.TrimPrefix(v, "v2.")); e == nil {
		t.Fatal("accepted unknown cipher version")
	}
	rotated, e := NewCredentials(base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef")))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = rotated.Open("org", "connection", v); e == nil {
		t.Fatal("accepted ciphertext sealed by a rotated key")
	}
}
func TestEgressRejectsMetadataRebindingRedirectAndAmbientProxy(t *testing.T) {
	p, _ := NewPolicy(nil)
	for _, raw := range []string{"http://example.com", "https://127.0.0.1", "https://169.254.169.254", "https://100.100.100.200", "https://[fd00:ec2::254]", "https://168.63.129.16", "https://user:pass@example.com", "https://example.com?q=x", "https://example.com/a/../b"} {
		if p.Validate(raw) == nil {
			t.Fatal("allowed", raw)
		}
	}
	var reached atomic.Int32
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached.Add(1); w.Write([]byte(`{}`)) }))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	p, _ = NewPolicy([]string{redirect.URL})
	client, e := p.client(redirect.URL, "openai", "key")
	if e != nil {
		t.Fatal(e)
	}
	defer client.CloseIdleConnections()
	req, _ := http.NewRequestWithContext(context.WithValue(context.Background(), rpcBudgetKey{}, &rpcBudget{}), "POST", redirect.URL+"/chat/completions", strings.NewReader("{}"))
	response, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if reached.Load() != 0 || response.StatusCode != 400 {
		t.Fatal("redirect followed", reached.Load())
	}
	p, _ = NewPolicy(nil)
	p.lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("93.184.216.34"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	client, e = p.client("https://model.example", "openai", "")
	if e != nil {
		t.Fatal(e)
	}
	req, _ = http.NewRequestWithContext(context.WithValue(context.Background(), rpcBudgetKey{}, &rpcBudget{}), "POST", "https://model.example/chat/completions", nil)
	response, e = client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	response.Body.Close()
	if response.StatusCode != 400 {
		t.Fatal("mixed public/private DNS was not rejected")
	}
}
func connectionForTest(t *testing.T, protocol, endpoint string) domain.Connection {
	t.Helper()
	c, e := domain.NewConnection(domain.ConnectionState{ID: "connection", OrganizationID: "org", Name: "test", Protocol: protocol, BaseURL: endpoint, Models: []string{"test-model"}, Version: 1})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func modelJSON(protocol string, tool bool) string {
	switch protocol {
	case "openai":
		if tool {
			return `{"id":"c1","choices":[{"index":0,"message":{"role":"assistant","tool_calls":[{"id":"call1","type":"function","function":{"name":"save_draft","arguments":"{\"title\":\"saved\"}"}}]},"finish_reason":"tool_calls"}]}`
		}
		return `{"id":"c2","choices":[{"index":0,"message":{"role":"assistant","content":"hello"},"finish_reason":"stop"}]}`
	case "anthropic":
		if tool {
			return `{"id":"m1","type":"message","role":"assistant","model":"test-model","content":[{"type":"tool_use","id":"call1","name":"save_draft","input":{"title":"saved"}}],"stop_reason":"tool_use","usage":{"input_tokens":1,"output_tokens":1}}`
		}
		return `{"id":"m2","type":"message","role":"assistant","model":"test-model","content":[{"type":"text","text":"hello"}],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`
	default:
		if tool {
			return `{"candidates":[{"content":{"role":"model","parts":[{"functionCall":{"name":"save_draft","args":{"title":"saved"}}}]},"finishReason":"STOP"}]}`
		}
		return `{"candidates":[{"content":{"role":"model","parts":[{"text":"hello"}]},"finishReason":"STOP"}]}`
	}
}
func writeStream(w http.ResponseWriter, protocol string) {
	w.Header().Set("Content-Type", "text/event-stream")
	switch protocol {
	case "openai":
		fmt.Fprint(w, "data: {\"id\":\"s1\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"hello\"}}]}\n\ndata: {\"id\":\"s1\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	case "anthropic":
		fmt.Fprint(w, "event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"s1\",\"type\":\"message\",\"role\":\"assistant\",\"model\":\"test-model\",\"content\":[],\"usage\":{\"input_tokens\":1,\"output_tokens\":0}}}\n\nevent: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\",\"text\":\"\"}}\n\nevent: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"hello\"}}\n\nevent: content_block_stop\ndata: {\"type\":\"content_block_stop\",\"index\":0}\n\nevent: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"},\"usage\":{\"output_tokens\":1}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n")
	default:
		fmt.Fprintf(w, "data: %s\n\n", modelJSON(protocol, false))
	}
}
func TestThreeProtocolsToolResultsStreamingAndErrorBudgets(t *testing.T) {
	for _, protocol := range []string{"openai", "anthropic", "gemini"} {
		t.Run(protocol, func(t *testing.T) {
			var mode atomic.Int32
			var calls atomic.Int32
			var gotToolResult atomic.Bool
			started := make(chan struct{}, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				body, e := io.ReadAll(io.LimitReader(r.Body, 2<<20))
				if e != nil {
					t.Error(e)
				}
				if r.URL.Query().Get("key") != "" {
					t.Error("secret in URL")
				}
				auth := r.Header.Get("Authorization")
				switch protocol {
				case "openai":
					if auth != "Bearer test-secret" {
						t.Error("wrong auth")
					}
				case "anthropic":
					if r.Header.Get("X-Api-Key") != "test-secret" || auth != "" {
						t.Error("wrong auth")
					}
				case "gemini":
					if r.Header.Get("X-Goog-Api-Key") != "test-secret" {
						t.Error("wrong auth")
					}
				}
				if strings.Contains(string(body), "tool-result") {
					gotToolResult.Store(true)
				}
				var parsed map[string]any
				if json.Unmarshal(body, &parsed) != nil {
					t.Error("invalid request body")
				}
				switch mode.Load() {
				case 1:
					writeStream(w, protocol)
				case 2:
					w.WriteHeader(503)
					w.Write([]byte(`{"error":"provider-secret-should-not-escape"}`))
				case 3:
					select {
					case started <- struct{}{}:
					default:
					}
					select {
					case <-r.Context().Done():
					case <-time.After(3 * time.Second):
					}
				case 4:
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(strings.Replace(modelJSON(protocol, false), "hello", strings.Repeat("x", 513<<10), 1)))
				case 5:
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(`{"malformed":true}`))
				default:
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(modelJSON(protocol, !strings.Contains(string(body), "tool-result"))))
				}
			}))
			defer server.Close()
			t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
			t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
			policy, _ := NewPolicy([]string{server.URL})
			models := NewModels(policy)
			cm, e := models.NewModel(context.Background(), connectionForTest(t, protocol, server.URL), "test-model", "test-secret")
			if e != nil {
				t.Fatal(e)
			}
			defer cm.Close()
			tool := &schema.ToolInfo{Name: "save_draft", Desc: "save a draft", ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"title": {Type: schema.String, Required: true}})}
			bound, e := cm.WithTools([]*schema.ToolInfo{tool})
			if e != nil {
				t.Fatal(e)
			}
			messages := []*schema.Message{schema.UserMessage("save a draft")}
			out, e := bound.Generate(context.Background(), messages)
			if e != nil || len(out.ToolCalls) != 1 || out.ToolCalls[0].Function.Name != "save_draft" {
				t.Fatal("tool call", out, e)
			}
			messages = append(messages, out, schema.ToolMessage("tool-result", out.ToolCalls[0].ID))
			out, e = bound.Generate(context.Background(), messages)
			if e != nil || out.Content != "hello" || !gotToolResult.Load() {
				t.Fatal("tool result", out, e)
			}
			mode.Store(1)
			stream, e := cm.Stream(context.Background(), []*schema.Message{schema.UserMessage("greet")})
			if e != nil {
				t.Fatal(e)
			}
			var text strings.Builder
			for {
				chunk, e := stream.Recv()
				if errors.Is(e, io.EOF) {
					break
				}
				if e != nil {
					t.Fatal("stream", e)
				}
				text.WriteString(chunk.Content)
			}
			stream.Close()
			if text.String() != "hello" {
				t.Fatal("stream content", text.String())
			}
			mode.Store(2)
			before := calls.Load()
			if _, e = cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("greet")}); !errors.Is(e, domain.ErrUnavailable) || strings.Contains(e.Error(), "provider-secret") {
				t.Fatal("raw provider error", e)
			}
			if calls.Load() != before+1 {
				t.Fatal("implicit SDK retry", calls.Load()-before)
			}
			mode.Store(4)
			if _, e = cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("greet")}); !errors.Is(e, domain.ErrBudget) {
				t.Fatal("output budget", e)
			}
			if _, e = cm.Generate(context.Background(), []*schema.Message{schema.UserMessage(strings.Repeat("x", 2<<20))}); !errors.Is(e, domain.ErrBudget) {
				t.Fatal("input budget", e)
			}
			mode.Store(5)
			if _, e = cm.Generate(context.Background(), []*schema.Message{schema.UserMessage("malformed")}); e == nil {
				t.Fatal("malformed model response accepted")
			}
			mode.Store(3)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			finished := make(chan error, 1)
			go func() { _, e := cm.Generate(ctx, []*schema.Message{schema.UserMessage("cancel")}); finished <- e }()
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("model did not start")
			}
			cancel()
			select {
			case e := <-finished:
				if !errors.Is(e, context.Canceled) {
					t.Fatal("in-flight cancellation", e)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("canceled model did not stop")
			}
			if _, e = cm.Generate(ctx, []*schema.Message{schema.UserMessage("already canceled")}); !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
		})
	}
}
