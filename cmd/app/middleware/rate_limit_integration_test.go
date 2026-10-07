package middleware

import (
	"context"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func TestRateLimitUsesIPFallbackAndHashedRedisKeys(t *testing.T) {
	client := redisTestClient(t)
	prefix := testRatePrefix()
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Request.RemoteAddr = "192.0.2.51:12345"
		c.Next()
	})
	engine.POST("/limited", RateLimit(ephemeral.NewRedis(client), prefix, 1, time.Hour, nil), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	for index, want := range []int{http.StatusNoContent, http.StatusTooManyRequests} {
		request := httptest.NewRequest(http.MethodPost, "/limited", nil)
		request.RemoteAddr = "192.0.2.51:12345"
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("request %d status = %d, want %d", index+1, response.Code, want)
		}
	}
	assertRateKeysHideValues(t, client, prefix, "192.0.2.51")
}

func TestOrganizationInvitationLimitsIncludeOrganizationDimension(t *testing.T) {
	client := redisTestClient(t)
	prefix := testRatePrefix()
	engine := gin.New()
	engine.POST("/api/v1/organizations/:organization_id/invitations",
		RateLimit(ephemeral.NewRedis(client), prefix+"-ip", 10, time.Hour, nil),
		RateLimit(ephemeral.NewRedis(client), prefix+"-org", 1, time.Hour, func(c *gin.Context) string { return c.Param("organization_id") }),
		func(c *gin.Context) { c.Status(http.StatusAccepted) },
	)
	call := func(orgID, ip string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/organizations/"+orgID+"/invitations", nil)
		request.RemoteAddr = ip + ":12345"
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		return response.Code
	}
	if got := call("org-a", "192.0.2.10"); got != http.StatusAccepted {
		t.Fatalf("first organization invitation status = %d", got)
	}
	if got := call("org-a", "192.0.2.11"); got != http.StatusTooManyRequests {
		t.Fatalf("organization limit did not combine different source IPs: status = %d", got)
	}
	if got := call("org-b", "192.0.2.12"); got != http.StatusAccepted {
		t.Fatalf("separate organization shared an invitation bucket: status = %d", got)
	}
	assertRateKeysHideValues(t, client, prefix+"-org", "org-a", "org-b")
}

func TestIdentityRateLimitsUseOperationNamespacesAndShareRegistrationBucket(t *testing.T) {
	client := redisTestClient(t)
	engine := gin.New()
	sharedPrefix := "identity-prefix-" + testRatePrefix()
	engine.POST("/scope-a", RateLimitIdentity(ephemeral.NewRedis(client), sharedPrefix+"-a", 10, 1, time.Hour, time.Hour, 0), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	engine.POST("/scope-b", RateLimitIdentity(ephemeral.NewRedis(client), sharedPrefix+"-b", 10, 1, time.Hour, time.Hour, 0), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	registrationPrefix := "registration-" + testRatePrefix()
	engine.POST("/register-a", RateLimitIdentity(ephemeral.NewRedis(client), registrationPrefix, 10, 1, time.Hour, time.Hour, 0), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	engine.POST("/resend-a", RateLimitIdentity(ephemeral.NewRedis(client), registrationPrefix, 10, 1, time.Hour, time.Hour, 0), func(c *gin.Context) { c.Status(http.StatusNoContent) })
	call := func(path, email string) int {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"email":"`+email+`"}`))
		request.Header.Set("Content-Type", "application/json")
		request.RemoteAddr = "192.0.2.73:12345"
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		return response.Code
	}
	if got := call("/scope-a", "same@example.com"); got != http.StatusNoContent {
		t.Fatalf("first operation namespace status = %d", got)
	}
	if got := call("/scope-b", "same@example.com"); got != http.StatusNoContent {
		t.Fatalf("second operation namespace collided with first: status = %d", got)
	}
	if got := call("/register-a", "member@example.com"); got != http.StatusNoContent {
		t.Fatalf("registration status = %d", got)
	}
	if got := call("/resend-a", "member@example.com"); got != http.StatusTooManyRequests {
		t.Fatalf("registration and resend did not share an account bucket: status = %d", got)
	}
	assertRateKeysHideValues(t, client, sharedPrefix+"-a", "same@example.com", "192.0.2.73")
	assertRateKeysHideValues(t, client, sharedPrefix+"-b", "same@example.com", "192.0.2.73")
	assertRateKeysHideValues(t, client, registrationPrefix, "member@example.com", "192.0.2.73")
}

func redisTestClient(t *testing.T) *redis.Client {
	t.Helper()
	address := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
	if address == "" {
		t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to a dedicated disposable Redis instance")
	}
	client := redis.NewClient(&redis.Options{Addr: address, Password: os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_PASSWORD"), DialTimeout: time.Second, ReadTimeout: time.Second, WriteTimeout: time.Second})
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		t.Fatalf("connect to designated Redis test instance: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func testRatePrefix() string { return fmt.Sprintf("test-%d", time.Now().UnixNano()) }

func assertRateKeysHideValues(t *testing.T, client *redis.Client, prefix string, rawValues ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	keys, err := client.Keys(ctx, "http:rate:"+prefix+":*").Result()
	if err != nil {
		t.Fatalf("read Redis test limiter keys: %v", err)
	}
	if len(keys) == 0 {
		t.Fatalf("no Redis keys found for prefix %q", prefix)
	}
	for _, key := range keys {
		for _, value := range rawValues {
			if strings.Contains(key, value) {
				t.Fatalf("Redis limiter key contains raw value %q: %s", value, key)
			}
		}
	}
}
