package infrastructure

import (
	"bufio"
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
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
	}
	Usage app.TokenUsage
	Error json.RawMessage
}

func (p *Provider) Generate(ctx context.Context, c app.Settings, secret, model string, msg []app.Message, stream bool, emit func(string) error) (app.TokenUsage, error) {
	var usage app.TokenUsage
	if !p.Ready() || p.Validate(c.URL) != nil {
		return usage, app.Unavailable
	}
	b, e := base64.StdEncoding.DecodeString(secret)
	if e != nil {
		return usage, app.Unavailable
	}
	key, e := p.box.Open(nil, nil, b, []byte(c.URL))
	if e != nil {
		return usage, app.Unavailable
	}
	payload := map[string]any{"messages": msg, "model": model, "max_tokens": c.Output, "stream": stream}
	if stream {
		payload["stream_options"] = map[string]bool{"include_usage": true}
	}
	data, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.URL, "/")+"/chat/completions", bytes.NewReader(data))
	if e != nil {
		return usage, app.Invalid
	}
	req.Header.Set("Authorization", "Bearer "+string(key))
	req.Header.Set("Content-Type", "application/json")
	t := &http.Transport{DisableKeepAlives: true, ResponseHeaderTimeout: 40 * time.Second, TLSHandshakeTimeout: 10 * time.Second}
	client := http.Client{Transport: t, Timeout: 85 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		if errors.Is(e, context.DeadlineExceeded) {
			return usage, context.DeadlineExceeded
		}
		return usage, app.Unavailable
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case 401, 403:
		return usage, app.ErrProviderAuth
	case 400, 422:
		return usage, app.Invalid
	case 429:
		return usage, app.Limited
	case 408, 504:
		return usage, context.DeadlineExceeded
	}
	if resp.StatusCode != 200 {
		return usage, app.Unavailable
	}
	body := io.LimitReader(resp.Body, 4<<20)
	var size int
	read := func(v completion) error {
		if len(v.Error) > 0 && string(v.Error) != "null" {
			return app.Unavailable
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
		text := v.Choices[0].Delta.Content
		if text == "" {
			text = v.Choices[0].Message.Content
		}
		size += len(text)
		if size > min(131072, c.Output*16) {
			return app.Unavailable
		}
		if emit != nil && text != "" {
			return emit(text)
		}
		return nil
	}
	if !stream || strings.Contains(resp.Header.Get("Content-Type"), "application/json") {
		var v completion
		if json.NewDecoder(body).Decode(&v) != nil || read(v) != nil || size == 0 {
			return usage, app.ErrProviderResponse
		}
		return usage, nil
	}
	scan := bufio.NewScanner(body)
	scan.Buffer(nil, 1<<20)
	for scan.Scan() {
		value, ok := strings.CutPrefix(scan.Text(), "data:")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		if value == "[DONE]" && size > 0 {
			return usage, nil
		}
		var v completion
		if json.Unmarshal([]byte(value), &v) != nil {
			return usage, app.ErrProviderResponse
		}
		if e := read(v); e != nil {
			return usage, e
		}
	}
	return usage, app.ErrProviderResponse
}
