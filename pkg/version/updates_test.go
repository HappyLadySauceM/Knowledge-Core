package version

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type localTransport struct{ server *httptest.Server }

func (l localTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	origin, _ := url.Parse(l.server.URL)
	local := req.Clone(req.Context())
	local.URL.Scheme, local.URL.Host = origin.Scheme, origin.Host
	return l.server.Client().Transport.RoundTrip(local)
}

func TestStableUpdateCheck(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "release.pub")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KNOWLEDGE_CORE_UPDATE_PUBLIC_KEY", path)
	t.Setenv("KNOWLEDGE_CORE_UPDATE_CHECK", "true")
	t.Setenv("KNOWLEDGE_CORE_COMBINED", "1")
	newer := "available"
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		newer = "external"
	}
	for _, tc := range []struct{ name, version, platform, runtime, want string }{
		{"new", "v1.10.0", "linux/amd64", "node24-musl", newer},
		{"same", "v1.9.0", "linux/amd64", "node24-musl", "current"},
		{"older", "v1.8.0", "linux/amd64", "node24-musl", "current"},
		{"candidate", "v2.0.0-rc.1", "linux/amd64", "node24-musl", "invalid_manifest"},
		{"platform", "v1.10.0", "linux/arm64", "node24-musl", "invalid_manifest"},
		{"runtime", "v1.10.0", "linux/amd64", "node26-musl", "external"},
		{"wrong branch", "v1.10.0", "linux/amd64", "node24-musl", "invalid_manifest"},
		{"wrong tag", "v1.10.0", "linux/amd64", "node24-musl", "invalid_manifest"},
		{"tamper", "v1.10.0", "linux/amd64", "node24-musl", "invalid_signature"},
		{"redirect", "v1.10.0", "linux/amd64", "node24-musl", "unavailable"},
		{"missing", "v1.10.0", "linux/amd64", "node24-musl", "no_release"},
		{"draft", "v1.10.0", "linux/amd64", "node24-musl", "invalid_manifest"},
		{"prerelease", "v1.10.0", "linux/amd64", "node24-musl", "invalid_manifest"},
		{"missing manifest", "v1.10.0", "linux/amd64", "node24-musl", "no_manifest"},
		{"rate limited", "v1.10.0", "linux/amd64", "node24-musl", "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Release{SourceBranch: "main", Version: tc.version, Platform: tc.platform, Runtime: tc.runtime, MinLauncher: 2, MinVersion: "v0.1.0", PublishedAt: time.Now(), Commit: strings.Repeat("a", 40), Size: 10, SHA256: strings.Repeat("0", 64), Archive: "knowledge-core-" + tc.version + "-linux-amd64.tar.gz"}
			if tc.name == "wrong branch" {
				r.SourceBranch = "release"
			}
			if tc.name == "wrong tag" {
				r.Version = "v1.11.0"
				r.Archive = "knowledge-core-v1.11.0-linux-amd64.tar.gz"
			}
			raw, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(raw)
			sig, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "tamper" {
				raw = append(raw, ' ')
			}
			var hits atomic.Int32
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				hits.Add(1)
				if tc.name == "redirect" {
					http.Redirect(w, req, "https://untrusted.invalid/", 302)
					return
				}
				if tc.name == "missing" {
					http.NotFound(w, req)
					return
				}
				switch req.URL.Path {
				case "/repos/HappyLadySauceM/Knowledge-Core/releases/latest":
					if req.Host != "api.github.com" {
						t.Errorf("unexpected release host %q", req.Host)
					}
					if tc.name == "rate limited" {
						w.WriteHeader(403)
						return
					}
					_ = json.NewEncoder(w).Encode(map[string]any{"tag_name": tc.version, "draft": tc.name == "draft", "prerelease": tc.name == "prerelease"})
				case "/HappyLadySauceM/Knowledge-Core/releases/download/" + tc.version + "/manifest.json":
					if tc.name == "missing manifest" {
						http.NotFound(w, req)
						return
					}
					_, _ = w.Write(raw)
				case "/HappyLadySauceM/Knowledge-Core/releases/download/" + tc.version + "/manifest.sig":
					_, _ = w.Write([]byte(base64.StdEncoding.EncodeToString(sig)))
				default:
					http.NotFound(w, req)
				}
			}))
			defer server.Close()
			t.Setenv("KNOWLEDGE_CORE_UPDATE_SOURCE", "https://untrusted.invalid/main")
			c := NewChecker()
			c.client.Transport = localTransport{server}
			c.status.Current.Version = "v1.9.0"
			got := c.Check(t.Context())
			if got.State != tc.want || got.Checking || got.CheckedAt == nil {
				t.Fatalf("unexpected status: %+v", got)
			}
			count := hits.Load()
			c.Check(t.Context())
			if hits.Load() != count {
				t.Fatal("duplicate check reached server")
			}
			if tc.name == "new" {
				target := Target{Version: tc.version, ManifestSHA256: fmt.Sprintf("%x", sha256.Sum256(raw))}
				if (newer == "available") != got.Matches(target) || got.Matches(Target{Version: tc.version, ManifestSHA256: "other"}) {
					t.Fatal("checked manifest binding failed")
				}
				if got.Latest == nil || got.Latest.Version != tc.version {
					t.Fatal("missing verified version")
				}
				c.status.CheckedAt = nil
				server.Close()
				failed := c.Check(t.Context())
				if failed.Matches(target) || failed.State != "unavailable" || failed.Latest != got.Latest || failed.VerifiedAt != got.VerifiedAt {
					t.Fatal("failed refresh lost last verified metadata")
				}
			}
		})
	}
}

func TestUpdateCheckerOffline(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_UPDATE_PUBLIC_KEY", filepath.Join(t.TempDir(), "missing"))
	for _, tc := range []struct{ enabled, want string }{{"false", "disabled"}, {"true", "missing_key"}} {
		t.Setenv("KNOWLEDGE_CORE_UPDATE_CHECK", tc.enabled)
		c := NewChecker()
		stop := c.Start(t.Context())
		stop()
		if status := c.Check(t.Context()); status.State != tc.want || status.CheckedAt != nil {
			t.Fatal(status)
		}
	}
}

func TestUpdateCheckCancellation(t *testing.T) {
	started := make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer s.Close()
	c := &Checker{client: &http.Client{Transport: localTransport{s}}}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	result := make(chan UpdateStatus, 1)
	go func() { result <- c.Check(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("request did not start")
	}
	if !c.Check(ctx).Checking {
		t.Fatal("overlapping check was not coalesced")
	}
	cancel()
	if status := <-result; status.State != "unavailable" || status.Checking {
		t.Fatal(status)
	}
}
