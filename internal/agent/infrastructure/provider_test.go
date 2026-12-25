package infrastructure

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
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
	for _, endpoint := range []string{"https://key@example.com", "http://8.8.8.8/v1", "file:///tmp/model", "https://169.254.169.254", "https://[fd00:ec2::254]", "https://[fe80::1]", "https://100.100.100.200", "https://0.0.0.0", "https://168.63.129.16"} {
		if p.Validate(t.Context(), endpoint) == nil {
			t.Errorf("unsafe URL %s", endpoint)
		}
	}
	for _, endpoint := range []string{server.URL, "http://[::1]:8080/v1", "http://192.168.1.1:8080/v1", "https://10.0.0.2/v1", "http://[fd00::1]/v1", "https://api.openai.com/v1"} {
		if p.Validate(t.Context(), endpoint) != nil {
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

func TestModelDNSChanges(t *testing.T) {
	p := NewProvider("")
	ip := netip.MustParseAddr("192.168.1.25")
	p.lookup = func(context.Context, string, string) ([]netip.Addr, error) { return []netip.Addr{ip}, nil }
	const endpoint = "http://model.local:3425/v1"
	if err := p.Validate(t.Context(), endpoint); err != nil {
		t.Fatal(err)
	}
	ip = netip.MustParseAddr("::ffff:8.8.8.8")
	if p.Validate(t.Context(), endpoint) != app.Invalid {
		t.Fatal("accepted public HTTP")
	}
	if _, err := p.dialModel(t.Context(), "tcp", "model.local:3425", false); err != app.Unavailable {
		t.Fatal("accepted changed HTTP address")
	}
	ip = netip.MustParseAddr("169.254.169.254")
	if _, err := p.dialModel(t.Context(), "tcp", "model.local:443", true); err != app.Unavailable {
		t.Fatal("accepted link-local HTTPS address")
	}
}
