// Package domain owns model connection and independent Agent configuration rules.
// Package domain 管理模型连接及独立 Agent 配置规则。
package domain

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid agent configuration")
	ErrForbidden   = errors.New("agent access denied")
	ErrNotFound    = errors.New("agent configuration not found")
	ErrConflict    = errors.New("agent configuration version conflict")
	ErrReferenced  = errors.New("agent configuration is referenced")
	ErrUnavailable = errors.New("agent model unavailable")
	ErrBudget      = errors.New("agent model budget exceeded")
)

// ConnectionState is a detached configuration snapshot, never a public credential response.
// ConnectionState 是独立配置快照，绝非公开凭据响应。
type ConnectionState struct {
	ID, OrganizationID, Name, Protocol, BaseURL, EncryptedKey string
	Models                                                    []string
	Version                                                   int64
}
type Connection struct{ state ConnectionState }

var skillID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$`)
var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`)

func Endpoint(raw string) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil || len(raw) > 2048 || u == nil || u.Hostname() == "" || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") || strings.ContainsAny(raw, "\\%") || strings.ContainsFunc(raw, unicode.IsSpace) {
		return nil, ErrInvalid
	}
	if u.Port() != "" {
		for _, r := range u.Port() {
			if r < '0' || r > '9' {
				return nil, ErrInvalid
			}
		}
	}
	for _, s := range strings.Split(u.Path, "/") {
		if s == "." || s == ".." {
			return nil, ErrInvalid
		}
	}
	return u, nil
}
func NewConnection(s ConnectionState) (Connection, error) {
	if s.ID == "" || s.OrganizationID == "" || strings.TrimSpace(s.Name) == "" || len(s.Name) > 200 || !utf8.ValidString(s.Name) || s.Version < 1 || len(s.Models) == 0 || len(s.Models) > 50 {
		return Connection{}, ErrInvalid
	}
	if s.Protocol != "openai" && s.Protocol != "anthropic" && s.Protocol != "gemini" {
		return Connection{}, ErrInvalid
	}
	if _, e := Endpoint(s.BaseURL); e != nil {
		return Connection{}, e
	}
	seen := map[string]bool{}
	for _, id := range s.Models {
		if !modelID.MatchString(id) || seen[id] {
			return Connection{}, ErrInvalid
		}
		for _, part := range strings.Split(id, "/") {
			if part == "." || part == ".." || part == "" {
				return Connection{}, ErrInvalid
			}
		}
		seen[id] = true
	}
	s.Models = append([]string(nil), s.Models...)
	return Connection{s}, nil
}
func (c Connection) Snapshot() ConnectionState {
	s := c.state
	s.Models = append([]string(nil), s.Models...)
	return s
}
func (c Connection) HasModel(id string) bool {
	for _, m := range c.state.Models {
		if m == id {
			return true
		}
	}
	return false
}

// AgentState is not an identity account or organization membership.
// AgentState 不是身份账号或组织成员资格。
type AgentState struct {
	ID, OrganizationID, Name, Duty, Prompt, ConnectionID, Model string
	Enabled                                                     bool
	Version                                                     int64
	SkillIDs                                                    []string
}
type Agent struct{ state AgentState }

func NewAgent(s AgentState) (Agent, error) {
	if s.ID == "" || s.OrganizationID == "" || strings.TrimSpace(s.Name) == "" || len(s.Name) > 100 || len(s.Duty) > 1000 || strings.TrimSpace(s.Prompt) == "" || len(s.Prompt) > 16000 || !utf8.ValidString(s.Name+s.Duty+s.Prompt) || s.ConnectionID == "" || !modelID.MatchString(s.Model) || s.Version < 1 {
		return Agent{}, ErrInvalid
	}
	if len(s.SkillIDs) > 10 {
		return Agent{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range s.SkillIDs {
		if !skillID.MatchString(id) || seen[id] {
			return Agent{}, ErrInvalid
		}
		seen[id] = true
	}
	s.SkillIDs = append([]string(nil), s.SkillIDs...)
	return Agent{s}, nil
}
func (a Agent) Snapshot() AgentState {
	s := a.state
	s.SkillIDs = append([]string(nil), s.SkillIDs...)
	return s
}
