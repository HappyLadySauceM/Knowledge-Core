package infrastructure

import (
	"context"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

type Policy struct {
	allowed map[string]bool
	lookup  func(context.Context, string, string) ([]netip.Addr, error)
}

func canonical(u *url.URL) string {
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
}
func NewPolicy(endpoints []string) (*Policy, error) {
	p := &Policy{allowed: map[string]bool{}, lookup: net.DefaultResolver.LookupNetIP}
	for _, raw := range endpoints {
		u, e := domain.Endpoint(raw)
		if e != nil {
			return nil, e
		}
		p.allowed[canonical(u)] = true
	}
	return p, nil
}
func (p *Policy) Validate(raw string) error {
	u, e := domain.Endpoint(raw)
	if e != nil {
		return e
	}
	if u.Scheme != "https" && !p.allowed[canonical(u)] {
		return domain.ErrInvalid
	}
	if ip, e := netip.ParseAddr(u.Hostname()); e == nil && !safeIP(ip, p.allowed[canonical(u)]) {
		return domain.ErrInvalid
	}
	return nil
}

var reserved = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"), netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16")}

func safeIP(ip netip.Addr, allow bool) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip == netip.MustParseAddr("fd00:ec2::254") || ip == netip.MustParseAddr("168.63.129.16") {
		return false
	}
	if ip.IsPrivate() || ip.IsLoopback() {
		return allow
	}
	if !ip.IsGlobalUnicast() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(ip) {
			return false
		}
	}
	return ip.Is4() || netip.MustParsePrefix("2000::/3").Contains(ip)
}

type rpcBudgetKey struct{}
type rpcBudget struct{ requests atomic.Int32 }

func (p *Policy) client(raw, protocol, key string) (*http.Client, error) {
	if e := p.Validate(raw); e != nil {
		return nil, e
	}
	base, _ := domain.Endpoint(raw)
	allow := p.allowed[canonical(base)]
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.MaxConnsPerHost = 2
	transport.MaxIdleConns = 2
	transport.MaxIdleConnsPerHost = 2
	transport.ResponseHeaderTimeout = 15 * time.Second
	transport.DisableCompression = true
	transport.DialTLSContext = nil
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(address)
		if e != nil || !strings.EqualFold(host, base.Hostname()) {
			return nil, domain.ErrUnavailable
		}
		expected := base.Port()
		if expected == "" {
			expected = "443"
			if base.Scheme == "http" {
				expected = "80"
			}
		}
		if port != expected {
			return nil, domain.ErrUnavailable
		}
		ips, e := p.lookup(ctx, "ip", host)
		if e != nil || len(ips) == 0 {
			return nil, domain.ErrUnavailable
		}
		for _, ip := range ips {
			if !safeIP(ip, allow) || (base.Scheme == "http" && !ip.IsPrivate() && !ip.IsLoopback()) {
				return nil, domain.ErrUnavailable
			}
		}
		dialer := net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].Unmap().String(), port))
	}
	guard := &guardTransport{transport, base, protocol, key}
	return &http.Client{Transport: guard, Timeout: 60 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

type guardTransport struct {
	transport     *http.Transport
	base          *url.URL
	protocol, key string
}

func (g *guardTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	budget, ok := req.Context().Value(rpcBudgetKey{}).(*rpcBudget)
	if !ok || budget.requests.Add(1) != 1 {
		return nil, domain.ErrUnavailable
	}
	prefix := strings.TrimRight(g.base.Path, "/")
	if req.URL.Scheme != g.base.Scheme || !strings.EqualFold(req.URL.Host, g.base.Host) || (prefix != "" && !strings.HasPrefix(req.URL.Path, prefix+"/")) || req.URL.User != nil || req.ContentLength > 2<<20 {
		return nil, domain.ErrUnavailable
	}
	request := req.Clone(req.Context())
	u := *req.URL
	request.URL = &u
	query := u.Query()
	query.Del("key")
	request.URL.RawQuery = query.Encode()
	request.Header.Del("Authorization")
	request.Header.Del("X-Api-Key")
	request.Header.Del("X-Goog-Api-Key")
	switch g.protocol {
	case "openai":
		if g.key != "" {
			request.Header.Set("Authorization", "Bearer "+g.key)
		}
	case "anthropic":
		if g.key != "" {
			request.Header.Set("X-Api-Key", g.key)
		}
	case "gemini":
		if g.key != "" {
			request.Header.Set("X-Goog-Api-Key", g.key)
		}
	}
	response, e := g.transport.RoundTrip(request)
	if e != nil {
		if req.Context().Err() != nil {
			return nil, req.Context().Err()
		}
		return unavailableResponse(req), nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// Provider failures are logged as a safe summary without headers, bodies, or credentials.
		// 厂商失败按安全摘要记录日志，不含请求头、响应体或凭据。
		slog.Default().WarnContext(req.Context(), "model endpoint returned a non-success status", "host", req.URL.Host, "path", req.URL.Path, "status_class", fmt.Sprintf("%dxx", response.StatusCode/100))
		response.Body.Close()
		return unavailableResponse(req), nil
	}
	response.Body = &boundedBody{ReadCloser: response.Body, left: 4 << 20}
	return response, nil
}

// SDK-specific retry defaults cannot repeat a model request or expose raw provider errors.
// SDK 自带的重试默认值不得重复模型请求，也不得暴露厂商原始错误。
func unavailableResponse(req *http.Request) *http.Response {
	return &http.Response{StatusCode: 400, Status: "400 Bad Request", Header: http.Header{"Content-Type": []string{"application/json"}, "X-Should-Retry": []string{"false"}}, Body: io.NopCloser(strings.NewReader(`{"error":{"message":"model unavailable","type":"invalid_request_error"}}`)), Request: req}
}

type boundedBody struct {
	io.ReadCloser
	left int64
}

func (b *boundedBody) Read(p []byte) (int, error) {
	if b.left == 0 {
		var extra [1]byte
		n, e := b.ReadCloser.Read(extra[:])
		if n > 0 {
			return 0, domain.ErrBudget
		}
		return 0, e
	}
	if int64(len(p)) > b.left {
		p = p[:b.left]
	}
	n, e := b.ReadCloser.Read(p)
	b.left -= int64(n)
	return n, e
}
