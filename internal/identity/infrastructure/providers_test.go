package infrastructure

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"github.com/redis/go-redis/v9"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

type githubTransport func(*http.Request) (*http.Response, error)

func (f githubTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGitHubRejectsOversizedAndTrailingJSON(t *testing.T) {
	for _, body := range []string{`{"value":"valid"}` + strings.Repeat(" ", 1<<20), `{"value":"valid"} {"value":"extra"}`} {
		client := NewGitHubClient("client", "secret", "https://example.com/callback", githubTransport(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
		}))
		req, _ := http.NewRequestWithContext(context.Background(), "GET", "https://api.github.com/user", nil)
		var value map[string]string
		if err := client.doJSON(req, &value); err == nil {
			t.Fatal("invalid provider response accepted")
		}
	}
}

func TestGitHubExchangeSendsPKCEAndReadsVerifiedIdentity(t *testing.T) {
	requests := 0
	client := NewGitHubClient("client", "test-client-secret", "https://example.com/callback", githubTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		body := ""
		switch r.URL.String() {
		case "https://github.com/login/oauth/access_token":
			input, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			form, err := url.ParseQuery(string(input))
			if err != nil {
				t.Fatal(err)
			}
			for key, value := range map[string]string{"client_id": "client", "client_secret": "test-client-secret", "code": "test-code", "code_verifier": "test-verifier", "redirect_uri": "https://example.com/callback"} {
				if form.Get(key) != value {
					t.Fatal("exchange input lost", key)
				}
			}
			body = `{"access_token":"test-access-token","token_type":"bearer"}`
		case "https://api.github.com/user":
			body = `{"id":123,"login":"user"}`
		case "https://api.github.com/user/emails":
			body = `[{"email":"Owner@Example.com","primary":true,"verified":true}]`
		default:
			t.Fatal("unexpected provider request")
		}
		if r.URL.Host == "api.github.com" && r.Header.Get("Authorization") != "Bearer test-access-token" {
			t.Fatal("API bearer missing")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	}))
	profile, err := client.Exchange(context.Background(), "test-code", "test-verifier", "read:user user:email")
	if err != nil || requests != 3 || profile.Subject != "123" || profile.Email != "owner@example.com" || !profile.EmailVerified {
		t.Fatal("verified identity not returned", err)
	}
	link, err := client.AuthorizationURL("test-state", "test-challenge")
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(link)
	if err != nil || u.Query().Get("state") != "test-state" || u.Query().Get("code_challenge") != "test-challenge" || u.Query().Get("code_challenge_method") != "S256" {
		t.Fatal("authorization protections missing", err)
	}
}

func TestOAuthStoreCancellationPreservesCauseAndPendingFlow(t *testing.T) {
	for _, backend := range []string{"memory", "redis"} {
		t.Run(backend, func(t *testing.T) {
			var cache ephemeral.Store = ephemeral.NewMemory(10)
			if backend == "redis" {
				addr := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
				if addr == "" {
					t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to disposable Redis")
				}
				cache = ephemeral.NewRedis(redis.NewClient(&redis.Options{Addr: addr, ContextTimeoutEnabled: true}))
			}
			defer cache.Close()
			store := NewStore(nil, cache)
			for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
				key := "cancel-" + time.Now().Format("150405.000000000")
				flow := application.OAuthFlow{Intent: application.OAuthLogin, Verifier: "test-verifier", ExpiresAt: time.Now().Add(time.Minute).Unix()}
				if err := store.SaveOAuthFlow(context.Background(), key, flow); err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithCancel(context.Background())
				if cause == context.DeadlineExceeded {
					cancel()
					ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
				}
				cancel()
				if _, err := store.ConsumeOAuthFlow(ctx, key); !errors.Is(err, cause) {
					t.Fatal("cancellation cause lost", err)
				}
				pending, err := store.ConsumeOAuthFlow(context.Background(), key)
				if err != nil || pending.Verifier != flow.Verifier {
					t.Fatal("canceled consumption removed state", err)
				}
			}
		})
	}
}

func TestGitHubTokenExchangeRejectsCredentialRedirect(t *testing.T) {
	requests := 0
	client := NewGitHubClient("client", "private-client-secret", "https://example.com/callback", githubTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		if requests == 1 {
			return &http.Response{StatusCode: 307, Body: io.NopCloser(strings.NewReader("")), Header: http.Header{"Location": []string{"https://other.example/token"}}, Request: r}, nil
		}
		return &http.Response{StatusCode: 400, Body: io.NopCloser(strings.NewReader("")), Header: make(http.Header), Request: r}, nil
	}))
	if _, err := client.Exchange(context.Background(), "private-code", "private-verifier", "read:user user:email"); err == nil {
		t.Fatal("redirect accepted")
	}
	if requests != 1 {
		t.Fatal("credential exchange followed redirect", requests)
	}
}

func TestGitHubDeclinedTokenDoesNotReachProfile(t *testing.T) {
	requests := 0
	client := NewGitHubClient("client", "test-secret", "https://example.com/callback", githubTransport(func(r *http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"access_token":"test-token","error":"bad_verification_code"}`)), Header: make(http.Header), Request: r}, nil
	}))
	if _, err := client.Exchange(context.Background(), "code", "verifier", "read:user user:email"); err == nil || requests != 1 {
		t.Fatal("declined exchange reached authenticated API", requests, err)
	}
}

func TestSocialProviderExchange(t *testing.T) {
	for _, provider := range []string{"qq", "wechat", "google"} {
		t.Run(provider, func(t *testing.T) {
			client := OAuthClient(provider, application.Channel{ClientID: "client", Secret: "secret", Callback: "https://example.org/callback"}).(*socialClient)
			link, e := client.AuthorizationURL("state", "pkce")
			if e != nil || !strings.Contains(link, "state=state") || strings.Contains(link, "secret") {
				t.Fatal("authorization parameters", e)
			}
			client.http.Transport = githubTransport(func(r *http.Request) (*http.Response, error) {
				body := `{"access_token":"token","openid":"opaque-id","id_token":"invalid"}`
				if r.URL.Query().Get("access_token") == "token" {
					body = `{"nickname":"小树"}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
			})
			p, e := client.Exchange(t.Context(), "code", "verifier", "")
			if provider == "google" {
				if e == nil {
					t.Fatal("invalid ID token accepted")
				}
				return
			}
			if e != nil || p.Subject != "opaque-id" || p.Name != "小树" || p.EmailVerified {
				t.Fatal("profile", p, e)
			}
		})
	}
}
