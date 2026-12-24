package app

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestLauncherGateway(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/readyz" {
			return
		}
		if r.Host != "site.test" || r.Header.Get("Origin") != "https://site.test" || r.URL.RequestURI() != "/api/v1/mcp?a=1" || r.Header.Get("X-Forwarded-For") != "bad, 192.0.2.1" {
			t.Error("incorrect upstream request")
		}
		w.Header().Add("Set-Cookie", "a=1; Secure")
		w.Header().Add("Set-Cookie", "b=2; Secure")
		_, _ = io.Copy(w, r.Body)
	}))
	defer api.Close()
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/version" {
			t.Error("unexpected web request")
		}
	}))
	defer web.Close()
	h := gateway(api.URL, web.URL)
	check := func(path string, status int) {
		t.Helper()
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s returned %d", path, w.Code)
		}
	}
	check("/readyz", 200)
	w := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "https://site.test/api/v1/mcp?a=1", strings.NewReader("payload"))
	req.Header.Set("Origin", "https://site.test")
	req.Header.Set("X-Forwarded-For", "bad")
	h.ServeHTTP(w, req)
	if w.Body.String() != "payload" || len(w.Header().Values("Set-Cookie")) != 2 {
		t.Fatal("response changed")
	}
	web.Close()
	check("/readyz", 503)
	check("/livez", 200)
}

func TestWebEnvironment(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "private")
	t.Setenv("KNOWLEDGE_CORE_WEB_ORIGIN", "https://site.test")
	env := webEnvironment()
	if strings.Contains(strings.Join(env, " "), "private") || !slices.Contains(env, "KNOWLEDGE_CORE_WEB_ORIGIN=https://site.test") {
		t.Fatalf("unexpected web environment")
	}
}

func TestLauncherChild(t *testing.T) {
	switch os.Getenv("KC_TEST_CHILD") {
	case "fail":
		t.Fatal("startup failure")
	case "wait":
		<-time.After(15 * time.Second)
		t.Fatal("launcher failed to stop child")
	}
}

func TestLauncherLifecycle(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer server.Close()
	child := func(mode string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=^TestLauncherChild$")
		cmd.Env = append(os.Environ(), "KC_TEST_CHILD="+mode)
		return cmd
	}
	for _, step := range []string{"api", "web", "cancel"} {
		t.Run(step, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			api, web := child("wait"), child("wait")
			apiURL, webURL := server.URL, server.URL
			if step == "api" {
				api = child("fail")
				apiURL = "http://127.0.0.1:0"
			}
			if step == "web" {
				web = child("fail")
				webURL = "http://127.0.0.1:0"
			}
			if step == "cancel" {
				ready := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { cancel() }))
				defer ready.Close()
				webURL = ready.URL
			}
			err := supervise(ctx, api, web, apiURL, webURL, "127.0.0.1:0")
			if ctx.Err() == context.DeadlineExceeded || (err == nil) != (step == "cancel") {
				t.Fatalf("unexpected result: %v", err)
			}
			if api.ProcessState == nil || (web.ProcessState == nil) != (step == "api") {
				t.Fatal("incorrect child lifecycle")
			}
		})
	}
}
