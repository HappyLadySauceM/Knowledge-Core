package infrastructure

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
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
	p := NewProvider(secret, server.URL)
	if p.Validate("http://example.com/v1") == nil || p.Validate("https://key@example.com") == nil {
		t.Fatal("unsafe URL")
	}
	for _, addr := range []string{"127.0.0.1:80", "[::1]:80", "169.254.169.254:80", "192.168.1.1:80"} {
		if _, e := publicDial(context.Background(), "tcp", addr); e != app.Unavailable {
			t.Fatal(addr, e)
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
	p := NewProvider(base64.StdEncoding.EncodeToString(make([]byte, 32)), server.URL)
	key, _ := p.Seal(server.URL, "fixture")
	var first string
	_, e := p.Generate(ctx, app.Settings{URL: server.URL, Output: 100}, key, "test", nil, true, func(text string) error { first = text; cancel(); return nil })
	if e == nil || first != "one" {
		t.Fatal("unexpected stream result", e)
	}
	<-finished
}
