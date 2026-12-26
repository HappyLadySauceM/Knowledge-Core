package infrastructure

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
)

type Provider struct {
	box cipher.AEAD
}

func NewProvider(secret string) *Provider {
	p := &Provider{}
	key, e := base64.StdEncoding.DecodeString(secret)
	if e == nil && len(key) == 32 {
		b, _ := aes.NewCipher(key)
		p.box, _ = cipher.NewGCMWithRandomNonce(b)
	}
	return p
}

func (p *Provider) Ready() bool { return p.box != nil }

func (p *Provider) Seal(endpoint, key string) (string, error) {
	if !p.Ready() {
		return "", app.Unavailable
	}
	return base64.StdEncoding.EncodeToString(p.box.Seal(nil, nil, []byte(key), []byte(endpoint))), nil
}

func (p *Provider) Validate(endpoint string) error {
	u, e := url.Parse(endpoint)
	if e != nil || len(endpoint) > 1024 || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(endpoint, "#") || (u.Scheme != "https" && u.Scheme != "http") {
		return app.Invalid
	}
	return nil
}

type completion struct {
	Choices []struct {
		Message, Delta app.Message
		FinishReason   string `json:"finish_reason"`
	}
	Usage app.TokenUsage
	Error json.RawMessage
}

func rejectsStreamOptions(body io.Reader) bool {
	var v struct {
		Error struct{ Param, Message string }
	}
	if json.NewDecoder(io.LimitReader(body, 8192)).Decode(&v) != nil {
		return false
	}
	return v.Error.Param == "stream_options" || v.Error.Param == "stream_options.include_usage" ||
		strings.Contains(strings.ToLower(v.Error.Message), "stream_options")
}

func requestFailure(err error) error {
	// A DNS failure can itself be wrapped in a TCP dial error.
	// TCP 拨号错误内部可能包含 DNS 解析错误。
	var dns *net.DNSError
	var op *net.OpError
	var cert *tls.CertificateVerificationError
	switch {
	case errors.As(err, &dns):
		if dns.Timeout() {
			return app.ErrProviderDNSTimeout
		}
		if dns.IsNotFound {
			return app.ErrProviderDNSNotFound
		}
		return app.ErrProviderDNS
	case errors.As(err, &op) && op.Op == "dial" && strings.HasPrefix(op.Net, "tcp"):
		if op.Timeout() {
			return app.ErrProviderTCPTimeout
		}
		if errors.Is(err, syscall.ECONNREFUSED) {
			return app.ErrProviderTCPRefused
		}
		return app.ErrProviderTCP
	case errors.As(err, &cert):
		return app.ErrProviderTLS
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, app.Invalid):
		return app.Invalid
	default:
		return app.ErrProviderNetwork
	}
}

func (p *Provider) Generate(ctx context.Context, c app.Settings, secret, model string, msg []app.Message, stream bool, emit func(string) error) (app.TokenUsage, error) {
	var usage app.TokenUsage
	if !p.Ready() || p.Validate(c.URL) != nil {
		return usage, app.Unavailable
	}
	b, e := base64.StdEncoding.DecodeString(secret)
	if e != nil {
		return usage, app.ErrProviderKey
	}
	key, e := p.box.Open(nil, nil, b, []byte(c.URL))
	if e != nil {
		return usage, app.ErrProviderKey
	}
	payload := map[string]any{"messages": msg, "model": model, "max_tokens": c.Output, "stream": stream}
	if stream {
		payload["stream_options"] = map[string]bool{"include_usage": true}
	}
	t := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 40 * time.Second, TLSHandshakeTimeout: 10 * time.Second}
	client := http.Client{Transport: t, Timeout: 85 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func() (*http.Response, error) {
		data, _ := json.Marshal(payload)
		req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.URL, "/")+"/chat/completions", bytes.NewReader(data))
		if e != nil {
			return nil, app.Invalid
		}
		req.Header.Set("Authorization", "Bearer "+string(key))
		req.Header.Set("Content-Type", "application/json")
		if stream {
			req.Header.Set("Accept", "text/event-stream, application/json")
		}
		return client.Do(req)
	}
	resp, e := request()
	// Retry only an explicit rejection of the optional usage field, before any generation.
	// 仅在生成前明确拒绝可选用量字段时重试一次。
	if e == nil && stream && (resp.StatusCode == 400 || resp.StatusCode == 422) && rejectsStreamOptions(resp.Body) {
		resp.Body.Close()
		delete(payload, "stream_options")
		resp, e = request()
	}
	if e != nil {
		return usage, requestFailure(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return usage, app.ProviderHTTPError(resp.StatusCode)
	}
	body := &io.LimitedReader{R: resp.Body, N: 4 << 20}
	isStream := stream && !strings.Contains(resp.Header.Get("Content-Type"), "application/json")
	var size int
	var stopped bool
	read := func(v completion) error {
		if len(v.Error) > 0 && string(v.Error) != "null" {
			if isStream {
				return app.ErrProviderStreamError
			}
			return app.ErrProviderJSONError
		}
		if v.Usage.Input != nil {
			usage.Input = v.Usage.Input
		}
		if v.Usage.Output != nil {
			usage.Output = v.Usage.Output
		}
		usage.Total = max(usage.Total, v.Usage.Total)
		if usage.Input != nil && usage.Output != nil && usage.Total == 0 {
			usage.Total = *usage.Input + *usage.Output
		}
		if len(v.Choices) == 0 {
			return nil
		}
		stopped = v.Choices[0].FinishReason == "stop"
		text := v.Choices[0].Delta.Content
		if text == "" {
			text = v.Choices[0].Message.Content
		}
		size += len(text)
		if size > min(131072, c.Output*16) {
			return app.ErrProviderOutputLimit
		}
		if emit != nil && text != "" {
			if err := emit(text); err != nil {
				return app.ErrAnswerWrite
			}
		}
		return nil
	}
	if !isStream {
		var v completion
		if err := json.NewDecoder(body).Decode(&v); err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				return usage, context.DeadlineExceeded
			}
			if body.N == 0 {
				return usage, app.ErrProviderBodyLimit
			}
			return usage, app.ErrProviderResponse
		}
		if err := read(v); err != nil {
			return usage, err
		}
		if size == 0 {
			return usage, app.ErrProviderEmpty
		}
		return usage, nil
	}
	scan := bufio.NewScanner(body)
	scan.Buffer(nil, 1<<20)
	var sawData bool
	for scan.Scan() {
		line := scan.Text()
		if event, ok := strings.CutPrefix(line, "event:"); ok && strings.TrimSpace(event) == "error" {
			return usage, app.ErrProviderStreamError
		}
		value, ok := strings.CutPrefix(line, "data:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		sawData = true
		if value == "[DONE]" {
			if size == 0 {
				return usage, app.ErrProviderEmpty
			}
			return usage, nil
		}
		var v completion
		if json.Unmarshal([]byte(value), &v) != nil {
			if body.N == 0 {
				return usage, app.ErrProviderBodyLimit
			}
			return usage, app.ErrProviderStreamFormat
		}
		if e := read(v); e != nil {
			return usage, e
		}
	}
	if errors.Is(scan.Err(), context.DeadlineExceeded) {
		return usage, context.DeadlineExceeded
	}
	if scan.Err() != nil {
		return usage, app.ErrProviderStreamRead
	}
	if body.N == 0 {
		return usage, app.ErrProviderBodyLimit
	}
	if !sawData {
		return usage, app.ErrProviderStreamNoData
	}
	if !stopped {
		return usage, app.ErrProviderStreamIncomplete
	}
	if size == 0 {
		return usage, app.ErrProviderEmpty
	}
	return usage, nil
}
