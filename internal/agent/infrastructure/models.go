package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"github.com/cloudwego/eino-ext/components/model/claude"
	"github.com/cloudwego/eino-ext/components/model/gemini"
	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"google.golang.org/genai"
	"io"
	"net/http"
	"strings"
)

type Models struct{ policy *Policy }

func NewModels(p *Policy) *Models { return &Models{p} }

type BoundedModel struct {
	raw       model.ToolCallingChatModel
	client    *http.Client
	model     string
	tools     map[string]bool
	toolBytes int
	root      context.Context
	cancel    context.CancelFunc
}

func (m *Models) NewModel(ctx context.Context, c domain.Connection, id, key string) (*BoundedModel, error) {
	if !c.HasModel(id) {
		return nil, domain.ErrInvalid
	}
	s := c.Snapshot()
	client, e := m.policy.client(s.BaseURL, s.Protocol, key)
	if e != nil {
		return nil, e
	}
	apiKey := key
	if apiKey == "" {
		apiKey = "knowledge-core-no-key"
	}
	maxTokens := 8192
	var raw model.ToolCallingChatModel
	switch s.Protocol {
	case "openai":
		raw, e = openai.NewChatModel(ctx, &openai.ChatModelConfig{APIKey: apiKey, BaseURL: s.BaseURL, Model: id, HTTPClient: client, MaxTokens: &maxTokens})
	case "anthropic":
		raw, e = claude.NewChatModel(ctx, &claude.Config{APIKey: apiKey, BaseURL: &s.BaseURL, Model: id, HTTPClient: client, MaxTokens: maxTokens})
	case "gemini":
		var cli *genai.Client
		cli, e = genai.NewClient(ctx, &genai.ClientConfig{APIKey: apiKey, Backend: genai.BackendGeminiAPI, HTTPClient: client, HTTPOptions: genai.HTTPOptions{BaseURL: s.BaseURL}})
		if e == nil {
			raw, e = gemini.NewChatModel(ctx, &gemini.Config{Client: cli, Model: id, MaxTokens: &maxTokens})
		}
	default:
		e = domain.ErrInvalid
	}
	if e != nil {
		client.CloseIdleConnections()
		return nil, domain.ErrUnavailable
	}
	root, cancel := context.WithCancel(ctx)
	return &BoundedModel{raw: raw, client: client, model: id, root: root, cancel: cancel, tools: map[string]bool{}}, nil
}
func (b *BoundedModel) Close() error            { b.cancel(); b.client.CloseIdleConnections(); return nil }
func (g *guardTransport) CloseIdleConnections() { g.transport.CloseIdleConnections() }
func (b *BoundedModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	if len(tools) > 20 {
		return nil, domain.ErrBudget
	}
	names := map[string]bool{}
	for _, tool := range tools {
		if tool == nil || tool.Name == "" || len(tool.Name) > 100 || names[tool.Name] {
			return nil, domain.ErrInvalid
		}
		names[tool.Name] = true
	}
	data, e := json.Marshal(tools)
	if e != nil || len(data) > 64<<10 {
		return nil, domain.ErrBudget
	}
	raw, e := b.raw.WithTools(tools)
	if e != nil {
		return nil, domain.ErrUnavailable
	}
	copy := *b
	copy.raw = raw
	copy.tools = names
	copy.toolBytes = len(data)
	return &copy, nil
}
func (b *BoundedModel) input(messages []*schema.Message) error {
	data, e := json.Marshal(messages)
	if e != nil || len(data)+b.toolBytes > 1<<20 {
		return domain.ErrBudget
	}
	return nil
}
func (b *BoundedModel) output(m *schema.Message, complete bool) (int, error) {
	if m == nil || (complete && strings.TrimSpace(m.Content) == "" && len(m.ToolCalls) == 0) {
		return 0, domain.ErrUnavailable
	}
	n := len(m.Content)
	if len(m.ToolCalls) > 20 {
		return 0, domain.ErrBudget
	}
	for _, tool := range m.ToolCalls {
		n += len(tool.ID) + len(tool.Function.Name) + len(tool.Function.Arguments)
		if tool.Function.Name != "" && !b.tools[tool.Function.Name] {
			return 0, domain.ErrInvalid
		}
		if complete && (tool.Function.Name == "" || !json.Valid([]byte(tool.Function.Arguments))) {
			return 0, domain.ErrInvalid
		}
	}
	if n > 512<<10 {
		return n, domain.ErrBudget
	}
	return n, nil
}
func modelError(ctx context.Context, e error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(e, domain.ErrBudget) {
		return domain.ErrBudget
	}
	return domain.ErrUnavailable
}
func (b *BoundedModel) Generate(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	if e := b.input(messages); e != nil {
		return nil, e
	}
	call, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(b.root, cancel)
	defer stop()
	defer cancel()
	call = context.WithValue(call, rpcBudgetKey{}, &rpcBudget{})
	opts = append(opts, model.WithModel(b.model), model.WithMaxTokens(8192))
	out, e := b.raw.Generate(call, messages, opts...)
	if e != nil {
		return nil, modelError(call, e)
	}
	if _, e = b.output(out, true); e != nil {
		return nil, e
	}
	return out, nil
}
func (b *BoundedModel) Stream(ctx context.Context, messages []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	if e := b.input(messages); e != nil {
		return nil, e
	}
	call, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(b.root, cancel)
	cleanup := func() { stop(); cancel() }
	call = context.WithValue(call, rpcBudgetKey{}, &rpcBudget{})
	opts = append(opts, model.WithModel(b.model), model.WithMaxTokens(8192))
	raw, e := b.raw.Stream(call, messages, opts...)
	if e != nil {
		cleanup()
		return nil, modelError(ctx, e)
	}
	used := 0
	var chunks []*schema.Message
	return schema.StreamReaderWithConvert(raw, func(m *schema.Message) (*schema.Message, error) {
		n, e := b.output(m, false)
		used += n
		chunks = append(chunks, m)
		if e != nil || used > 512<<10 || len(chunks) > 10000 {
			cleanup()
			if e == nil {
				e = domain.ErrBudget
			}
			return nil, e
		}
		return m, nil
	}, schema.WithErrWrapper(func(e error) error {
		defer cleanup()
		if errors.Is(e, io.EOF) {
			return e
		}
		return modelError(ctx, e)
	}), schema.WithOnEOF(func() (any, error) {
		defer cleanup()
		if len(chunks) == 0 {
			return nil, domain.ErrUnavailable
		}
		if len(chunks) > 0 {
			merged, e := schema.ConcatMessages(chunks)
			if e != nil {
				return nil, domain.ErrUnavailable
			}
			if _, e = b.output(merged, true); e != nil {
				return nil, e
			}
		}
		return nil, io.EOF
	})), nil
}
func (m *Models) Probe(ctx context.Context, c domain.Connection, id, key string) (string, error) {
	cm, e := m.NewModel(ctx, c, id, key)
	if e != nil {
		return "", e
	}
	defer cm.Close()
	out, e := cm.Generate(ctx, []*schema.Message{schema.UserMessage("Reply with a short greeting only. Do not call tools.")})
	if e != nil {
		return "", e
	}
	if len(out.Content) > 2048 || strings.TrimSpace(out.Content) == "" {
		return "", domain.ErrUnavailable
	}
	return out.Content, nil
}
