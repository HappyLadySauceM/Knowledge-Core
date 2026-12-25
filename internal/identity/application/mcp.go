package application

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"
)

var ErrMCP = errors.New("invalid access grant")
var MCPScopeNames = []string{"read", "write", "publish", "withdraw", "delete", "media", "visibility", "comments", "site", "summary", "pages", "page_publish"}

type MCPToken struct {
	ID              string `json:"ID"`
	Name            string `json:"Name"`
	Actor           string `json:"-"`
	SecurityVersion int64  `json:"-"`
	Digest          string `json:"-"`
	Scopes          string `json:"Scopes"`
	Expires         int64  `json:"Expires"`
	LastUsed        int64  `json:"LastUsed"`
}
type MCPChange struct {
	FullText bool   `json:"FullText,omitempty"`
	Field    string `json:"Field"`
	Before   string `json:"Before"`
	After    string `json:"After"`
}

type MCPLog struct {
	DurationMS *int64 `json:"DurationMS"`
	Impact     string `json:"Impact"`
	Added      *int   `json:"Added"`
	Removed    *int   `json:"Removed"`
	TargetName string `json:"TargetName"`
	Failure    string `json:"Failure"`
	ID         string `json:"ID"`
	TokenID    string `json:"TokenID"`
	Name       string `json:"Name"`
	Operation  string `json:"Operation"`
	Target     string `json:"Target"`
	Success    bool   `json:"Success"`
	Created    int64  `json:"Created"`
}
type MCPUsage struct {
	Day      string `json:"Day"`
	Calls    int64  `json:"Calls"`
	Failures int64  `json:"Failures"`
}

type MCPStore interface {
	Enabled(context.Context) (bool, error)
	Switch(context.Context, bool) error
	Tokens(context.Context, string) ([]MCPToken, error)
	Find(context.Context, string) (MCPToken, error)
	Save(context.Context, MCPToken, string) error
	Revoke(context.Context, string, string) error
	Log(context.Context, MCPLog, []MCPChange) error
	Changes(context.Context, string) ([]MCPChange, error)
	VisitLogs(context.Context, int64, int64, func(MCPLog)) error
	Logs(context.Context, int64, string, int, int) ([]MCPLog, error)
	Usage(context.Context, string) ([]MCPUsage, error)
}
type MCPAccess struct {
	Store MCPStore
	Auth  *Service
}

func (t MCPToken) Allows(scope string) bool { return strings.Contains(","+t.Scopes+",", ","+scope+",") }

// MCPNoExpiry reserves the maximum supported Unix timestamp for non-expiring grants.
// MCPNoExpiry 将接口支持的最大时间戳保留给无期限授权。
const MCPNoExpiry int64 = 253402300799

func validExpiry(expires, now int64) bool {
	return expires == MCPNoExpiry || (expires > now && expires < MCPNoExpiry)
}

type Grant struct {
	Name   string   `json:"Name"`
	Scopes []string `json:"Scopes"`
	// Unix seconds. Use 253402300799 for no expiration.
	// Unix 秒，253402300799 表示无期限。
	Expires int64 `json:"Expires"`
	Rotate  bool  `json:"Rotate"`
}

// Issue reveals the generated bearer only after persistence succeeds.
// Issue 仅在持久化成功后返回新令牌原文。
func (m MCPAccess) Issue(ctx context.Context, actor, id string, g Grant) (string, error) {
	if strings.TrimSpace(g.Name) == "" || len(g.Name) > 128 || len(g.Scopes) == 0 || len(g.Scopes) > len(MCPScopeNames) || !validExpiry(g.Expires, time.Now().Unix()) {
		return "", ErrMCP
	}
	allowed := map[string]bool{}
	for _, s := range MCPScopeNames {
		allowed[s] = true
	}
	for _, s := range g.Scopes {
		if !allowed[s] {
			return "", ErrMCP
		}
		delete(allowed, s)
	}
	u, e := m.Auth.Me(ctx, actor)
	if e != nil || u.Status != "active" || u.MustChangePassword {
		return "", ErrMCP
	}
	t := MCPToken{ID: id, Actor: actor, SecurityVersion: u.SecurityVersion, Name: g.Name, Scopes: strings.Join(g.Scopes, ","), Expires: g.Expires}
	mode := "update"
	raw := ""
	if id == "" || g.Rotate {
		mode = "rotate"
		raw = "kc_" + rand.Text() + rand.Text()
		t.Digest = digest(raw)
		if id == "" {
			mode = "create"
			t.ID = rand.Text()
		}
	}
	if e = m.Store.Save(ctx, t, mode); e != nil {
		return "", e
	}
	return raw, nil
}

// Verify checks grant expiry and current account eligibility independently of the session security version.
// Verify 检查授权期限和当前账号资格，不依赖登录会话的安全版本。
func (m MCPAccess) Verify(ctx context.Context, raw string) (MCPToken, error) {
	if !strings.HasPrefix(raw, "kc_") {
		return MCPToken{}, ErrMCP
	}
	t, e := m.Store.Find(ctx, digest(raw))
	if e != nil || !validExpiry(t.Expires, time.Now().Unix()) {
		return MCPToken{}, ErrMCP
	}
	u, e := m.Auth.Me(ctx, t.Actor)
	if e != nil || u.Status != "active" || u.MustChangePassword {
		return MCPToken{}, ErrMCP
	}
	return t, nil
}
