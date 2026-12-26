package infrastructure

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
)

func TestEndpointIsolation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); http.Redirect(w, r, "/redirect", 307) }))
	defer server.Close()
	secret := base64.StdEncoding.EncodeToString(make([]byte, 32))
	p := NewProvider(secret)
	for _, endpoint := range []string{
		"https://key@example.com",
		"file:///tmp/model",
		"http://",
		"https://example.com/v1?key=x",
		"http://example.com/#fragment",
	} {
		if p.Validate(endpoint) == nil {
			t.Errorf("malformed model URL accepted: %s", endpoint)
		}
	}
	for _, endpoint := range []string{
		"http://model.local:3425/v1",
		"http://203.0.113.1/v1",
		"https://169.254.169.254",
		"https://[fd00:ec2::254]",
		"https://[fe80::1]",
		"https://100.100.100.200",
		"http://[::ffff:100.100.100.200]:3425/v1",
		"https://168.63.129.16",
		server.URL,
		"http://[::1]:8080/v1",
		"http://192.168.1.1:8080/v1",
		"https://10.0.0.2/v1",
		"http://[fd00::1]/v1",
		"https://api.openai.com/v1",
		"http://100.64.0.1:3425/v1",
		"https://100.127.255.254/v1",
	} {
		if p.Validate(endpoint) != nil {
			t.Errorf("rejected model %s", endpoint)
		}
	}
	key, _ := p.Seal(server.URL, "test")
	_, e := p.Generate(context.Background(), app.Settings{URL: server.URL}, key, "test", nil, false, nil)
	if e == nil || requests.Load() != 1 {
		t.Fatal("redirect followed")
	}
}

func TestCancelStream(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	finished := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer close(finished)
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Error(err)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"one\"}}]}\n\n"))
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
			t.Error("model connection remained open")
		}
	}))
	defer server.Close()
	p := NewProvider(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	key, _ := p.Seal(server.URL, "fixture")
	var first string
	_, e := p.Generate(ctx, app.Settings{URL: server.URL, Output: 100}, key, "test", nil, true, func(text string) error { first = text; cancel(); return nil })
	if e == nil || first != "one" {
		t.Fatal("unexpected stream result", e)
	}
	<-finished
}

func TestCompatibleChatStream(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		requests   int32
		tokens     int
		want       error
	}{
		{"usage", "data: {\"choices\":[],\"usage\":{\"total_tokens\":12}}\n\ndata: [DONE]\n\n", 1, 12, nil},
		{"unsupported options", "data: [DONE]\n\n", 2, 0, nil},
		{"explicit stop", "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n", 1, 0, nil},
		{"truncated", "", 1, 0, app.ErrProviderStreamIncomplete},
		{"error frame", "data: {\"error\":{\"message\":\"fixture-secret\"}}\n\n", 1, 0, app.ErrProviderStreamError},
		{"error event", "event: error\ndata: fixture-secret\n\n", 1, 0, app.ErrProviderStreamError},
		{"malformed", "data: fixture-secret\n\n", 1, 0, app.ErrProviderStreamFormat},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				n := calls.Add(1)
				var payload struct {
					Model   string
					Stream  bool
					Options *struct {
						Usage bool `json:"include_usage"`
					} `json:"stream_options"`
				}
				if json.NewDecoder(r.Body).Decode(&payload) != nil || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fixture" || payload.Model != "group/hy4-flash" || !payload.Stream {
					t.Error("invalid chat request")
				}
				if n == 1 && (payload.Options == nil || !payload.Options.Usage) || n > 1 && payload.Options != nil {
					t.Error("unexpected usage options")
				}
				if tc.requests == 2 && n == 1 {
					w.WriteHeader(400)
					io.WriteString(w, `{"error":{"param":"stream_options","code":"unsupported_parameter"}}`)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Go 入门\"}}]}\n\n"+tc.body)
			}))
			defer server.Close()
			p := NewProvider(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			c := app.Settings{URL: server.URL + "/v1/", Output: 256}
			key, _ := p.Seal(c.URL, "fixture")
			var answer string
			usage, err := p.Generate(t.Context(), c, key, "group/hy4-flash", nil, true, func(s string) error { answer += s; return nil })
			if err != tc.want || answer != "Go 入门" || calls.Load() != tc.requests || usage.Total != tc.tokens {
				t.Fatalf("answer %q, calls %d, usage %v, error %v", answer, calls.Load(), usage, err)
			}
		})
	}
}

func TestProviderDialDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name        string
		cause, want error
	}{
		{"dns", &net.DNSError{Name: "fixture.invalid", Err: "fixture-secret", IsNotFound: true}, app.ErrProviderDNSNotFound},
		{"dns failure", &net.DNSError{Name: "fixture.invalid", Err: "fixture-secret"}, app.ErrProviderDNS},
		{"dns timeout", &net.DNSError{Name: "fixture.invalid", Err: "fixture-secret", IsTimeout: true}, app.ErrProviderDNSTimeout},
		{"tcp refused", syscall.ECONNREFUSED, app.ErrProviderTCPRefused},
		{"tcp timeout", context.DeadlineExceeded, app.ErrProviderTCPTimeout},
		{"tcp unreachable", syscall.ENETUNREACH, app.ErrProviderTCP},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := &url.Error{Op: "Post", URL: "http://fixture.invalid/private", Err: &net.OpError{Op: "dial", Net: "tcp", Err: tc.cause}}
			if got := requestFailure(wrapped); got != tc.want {
				t.Errorf("unexpected diagnosis %v", got)
			}
		})
	}
}

func TestProviderResponseDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name, format, body string
		want               error
	}{
		{"json error", "application/json", `{"error":{"message":"fixture-secret"}}`, app.ErrProviderJSONError},
		{"bad json", "application/json", "fixture-secret", app.ErrProviderResponse},
		{"no data", "text/html", "<html>fixture-secret</html>", app.ErrProviderStreamNoData},
		{"empty", "text/event-stream", "data: [DONE]\n\n", app.ErrProviderEmpty},
		{"line limit", "text/event-stream", "data: " + strings.Repeat("x", 1<<20), app.ErrProviderStreamRead},
		{"body limit", "text/event-stream", strings.Repeat(": comment\n", 420000), app.ErrProviderBodyLimit},
		{"output limit", "text/event-stream", `data: {"choices":[{"delta":{"content":"` + strings.Repeat("x", 1025) + `"}}]}`, app.ErrProviderOutputLimit},
		{"write", "text/event-stream", `data: {"choices":[{"delta":{"content":"text"}}]}`, app.ErrAnswerWrite},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", tc.format)
				io.WriteString(w, tc.body)
			}))
			defer server.Close()
			p := NewProvider(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			key, _ := p.Seal(server.URL, "fixture")
			_, err := p.Generate(t.Context(), app.Settings{URL: server.URL, Output: 64}, key, "fixture", nil, true, func(string) error { return io.ErrClosedPipe })
			if err != tc.want {
				t.Fatalf("unexpected diagnosis %v", err)
			}
		})
	}
}
