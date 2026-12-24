package application

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

type Policy struct {
	Version       int64            `json:"Version"`
	Pair          int              `json:"Pair"`
	PairMinutes   int              `json:"PairMinutes"`
	LockMinutes   int              `json:"LockMinutes"`
	Repeat        int              `json:"Repeat"`
	RepeatMinutes int              `json:"RepeatMinutes"`
	Account       int              `json:"Account"`
	IPs           int              `json:"IPs"`
	Source        int              `json:"Source"`
	Accounts      int              `json:"Accounts"`
	SourceMinutes int              `json:"SourceMinutes"`
	SourceLock    int              `json:"SourceLock"`
	SourceRepeat  int              `json:"SourceRepeat"`
	Days          int              `json:"Days"`
	Rates         map[string]int64 `json:"Rates"`
}

func DefaultPolicy() Policy {
	return Policy{Pair: 5, PairMinutes: 15, LockMinutes: 15, Repeat: 3, RepeatMinutes: 60, Account: 10, IPs: 3, Source: 20, Accounts: 5, SourceMinutes: 10, SourceLock: 30, SourceRepeat: 3, Days: 30, Rates: map[string]int64{
		"identity-login": 30, "identity-register": 10, "identity-reset": 30, "identity-reset-complete": 20, "identity-verify": 10, "oauth-start": 30, "oauth-callback": 60, "oauth-bind": 10, "identity-password-change": 20, "identity-reauthenticate": 20, "blog-comment": 15, "blog-links": 5, "mail-test": 5,
	}}
}

type Source struct{ IP, Device, DeviceKey string }
type SecurityEvent struct {
	ID        string `json:"ID"`
	UserID    string `json:"UserID"`
	IP        string `json:"IP"`
	Device    string `json:"Device"`
	Kind      string `json:"Kind"`
	Level     string `json:"Level"`
	Detail    string `json:"Detail"`
	Actor     string `json:"Actor"`
	Created   int64  `json:"Created"`
	UntilAt   int64  `json:"UntilAt"`
	SessionID string `json:"-"`
	DeviceKey string `json:"-"`
}
type EventFilter struct {
	User, IP, Query, Kind string
	Active                bool
	Offset                int
}
type SecurityStore interface {
	LoadSetting(context.Context, string, any) (int64, error)
	SaveSetting(context.Context, string, any, int64) error
	RecordEvent(context.Context, SecurityEvent, int) error
	Events(context.Context, EventFilter) ([]SecurityEvent, error)
	Overview(context.Context) (map[string]int64, error)
	Blocked(context.Context, string) (int64, error)
	Restriction(context.Context, string) (SecurityEvent, error)
	Release(context.Context, string, string) error
	SessionEvents(context.Context, []string) ([]SecurityEvent, error)
	KnownDevice(context.Context, string, string) (bool, error)
	Affected(context.Context, []string, []string) (int64, error)
}
type AtomicState interface {
	Update(context.Context, []string, time.Duration, func([]string) error) error
}
type Throttled struct{ Seconds int64 }

func (t *Throttled) Error() string { return "try again later" }
func (s *Service) Policy(ctx context.Context) (Policy, error) {
	p := DefaultPolicy()
	if s.deps.Security == nil {
		return p, nil
	}
	v, e := s.deps.Security.LoadSetting(ctx, "policy", &p)
	p.Version = v
	return p, e
}
func (s *Service) SavePolicy(ctx context.Context, p Policy) error {
	if p.Days < 7 || p.Days > 180 || p.IPs > p.Account || p.Accounts > p.Source || p.IPs < 2 || p.Accounts < 2 {
		return ErrConflict
	}
	for _, v := range []int{p.Pair, p.PairMinutes, p.LockMinutes, p.Repeat, p.RepeatMinutes, p.Account, p.Source, p.SourceMinutes, p.SourceLock, p.SourceRepeat} {
		if v < 1 || v > 1440 {
			return ErrConflict
		}
	}
	defaults := DefaultPolicy()
	if len(p.Rates) != len(defaults.Rates) {
		return ErrConflict
	}
	for k := range defaults.Rates {
		if p.Rates[k] < 1 || p.Rates[k] > 10000 {
			return ErrConflict
		}
	}
	return s.deps.Security.SaveSetting(ctx, "policy", p, p.Version)
}
func (s *Service) RequestLimit(ctx context.Context, ip, scope string, n int64) (int64, error) {
	if s.deps.Security == nil || DefaultPolicy().Rates[scope] == 0 {
		return n, nil
	}
	p, e := s.Policy(ctx)
	if e != nil {
		return 0, ErrUnavailable
	}
	if limit := p.Rates[scope]; limit > 0 {
		until, e := s.deps.Security.Blocked(ctx, ip)
		if e != nil {
			return 0, ErrUnavailable
		}
		if until > time.Now().Unix() {
			return 0, &Throttled{until - time.Now().Unix()}
		}
		return limit, nil
	}
	return n, nil
}
func (s *Service) Track(ctx context.Context, src Source, v SecurityEvent) error {
	if s.deps.Security == nil {
		return nil
	}
	p, e := s.Policy(ctx)
	if e != nil {
		return e
	}
	v.ID, e = cryptoutil.NewID()
	if e != nil {
		return e
	}
	if v.IP == "" {
		v.IP = src.IP
	}
	v.Device = src.Device
	v.DeviceKey = digest(src.DeviceKey)
	v.Created = time.Now().Unix()
	if v.Level == "" {
		v.Level = "normal"
	}
	if v.Kind == "login" && src.DeviceKey != "" {
		known, err := s.deps.Security.KnownDevice(ctx, v.UserID, v.DeviceKey)
		if err == nil && !known {
			v.Level = "low"
		}
	}
	if e = s.deps.Security.RecordEvent(ctx, v, p.Days); e != nil {
		return e
	}
	if v.Level == "high" || v.Kind == "password" || v.Kind == "bind" || v.Kind == "unbind" {
		s.alert(ctx, v)
	}
	return nil
}
func (s *Service) Events(ctx context.Context, f EventFilter, self bool) ([]SecurityEvent, error) {
	if f.Offset < 0 || f.Offset > 100000 || len(f.Query) > 256 {
		return nil, ErrConflict
	}
	rows, e := s.deps.Security.Events(ctx, f)
	if self {
		for i := range rows {
			rows[i].IP = MaskedIP(rows[i].IP)
			rows[i].Actor = ""
			rows[i].Detail = ""
		}
	}
	return rows, e
}
func MaskedIP(ip string) string {
	a, e := netip.ParseAddr(ip)
	if e != nil {
		return ""
	}
	a = a.Unmap()
	n := 48
	if a.Is4() {
		n = 24
	}
	return netip.PrefixFrom(a, n).Masked().String()
}
func (s *Service) Overview(ctx context.Context) (map[string]int64, error) {
	return s.deps.Security.Overview(ctx)
}
func (s *Service) Ban(ctx context.Context, actor string, src Source, ip, reason string, minutes int) error {
	a, e := netip.ParseAddr(ip)
	if e != nil || a.Zone() != "" || a.Unmap().String() == src.IP || strings.TrimSpace(reason) == "" || len(reason) > 256 {
		return ErrConflict
	}
	switch minutes {
	case 15, 60, 1440, 10080:
	default:
		return ErrConflict
	}
	return s.Track(ctx, src, SecurityEvent{Actor: actor, Kind: "manual", Level: "medium", IP: a.Unmap().String(), Detail: reason, UntilAt: time.Now().Unix() + int64(minutes)*60})
}

type failures struct {
	Count, Pending, Strikes int
	End, Until, Day, Lease  int64
	Seen                    map[string]bool
}

func (f *failures) expire(now int64) {
	if f.End <= now {
		f.End = 0
		f.Count = 0
		f.Seen = nil
	}
	if f.Day <= now {
		f.Strikes = 0
		f.Day = now + 86400
	}
	if f.Lease <= now {
		f.Pending = 0
	}
}
func (f *failures) add(now int64, minutes int, target string, distinct int) {
	if f.End == 0 {
		f.End = now + int64(minutes)*60
	}
	f.Count++
	if f.Seen == nil {
		f.Seen = map[string]bool{}
	}
	if len(f.Seen) < distinct {
		f.Seen[target] = true
	}
}
func riskKeys(id, ip string) []string {
	return []string{"risk:pair:" + digest(id+"|"+ip), "risk:user:" + digest(id), "risk:ip:" + digest(ip)}
}
func (s *Service) Unlock(ctx context.Context, actor string, src Source, id, uid string) error {
	var v SecurityEvent
	if id != "" {
		var e error
		v, e = s.deps.Security.Restriction(ctx, id)
		if e != nil {
			return e
		}
	} else if !domain.ValidID(uid) {
		return ErrConflict
	}
	rows := []SecurityEvent{v}
	if uid != "" {
		rows = nil
		for offset := 0; ; offset += 50 {
			batch, e := s.deps.Security.Events(ctx, EventFilter{User: uid, Active: true, Offset: offset})
			if e != nil {
				return e
			}
			rows = append(rows, batch...)
			if len(batch) < 50 {
				break
			}
		}
		rows = append(rows, SecurityEvent{UserID: uid, Kind: "account"})
	}
	for _, r := range rows {
		keys := riskKeys(r.UserID, r.IP)
		switch r.Kind {
		case "pair":
			keys = keys[:1]
		case "account":
			keys = keys[1:2]
		case "source":
			keys = keys[2:]
		default:
			continue
		}
		if e := s.deps.State.Update(ctx, keys, time.Hour, func(a []string) error { clear(a); return nil }); e != nil {
			return ErrUnavailable
		}
	}
	if e := s.deps.Security.Release(ctx, id, uid); e != nil {
		return e
	}
	return s.Track(ctx, src, SecurityEvent{Actor: actor, Kind: "unlock", UserID: uid, Detail: id})
}

// checkPassword reserves capacity before hashing and settles it against the latest shared state.
// checkPassword 在密码验证前预占额度，验证后按最新共享状态结算。
func (s *Service) checkPassword(ctx context.Context, src Source, a domain.Account, identifier, password string) (bool, error) {
	v := a.Snapshot()
	if s.deps.State == nil || src.IP == "" {
		return s.deps.Passwords.Verify(ctx, v.PasswordHash, password)
	}
	p, e := s.Policy(ctx)
	if e != nil {
		return false, ErrUnavailable
	}
	id := string(v.ID)
	if id == "" {
		id = digest(strings.ToLower(strings.TrimSpace(identifier)))
	}
	var events []SecurityEvent
	var blocked int64
	update := func(stage string) error {
		return s.deps.State.Update(ctx, riskKeys(id, src.IP), 24*time.Hour, func(values []string) error {
			events = nil
			blocked = 0
			now := time.Now().Unix()
			var state [3]failures
			for i, x := range values {
				if x != "" {
					if e := json.Unmarshal([]byte(x), &state[i]); e != nil {
						return e
					}
				}
				state[i].expire(now)
			}
			pair, user, ip := &state[0], &state[1], &state[2]
			if stage == "reserve" {
				for _, f := range state {
					if f.Until > now {
						return &Throttled{f.Until - now}
					}
				}
				if pair.Count+pair.Pending >= p.Pair || user.Pending >= p.Account || ip.Pending >= p.Source {
					return &Throttled{1}
				}
				for i := range state {
					state[i].Pending++
					state[i].Lease = now + 60
				}
			} else {
				for i := range state {
					if state[i].Pending > 0 {
						state[i].Pending--
					}
				}
				if stage == "success" {
					for _, f := range state {
						if f.Until > now {
							blocked = max(blocked, f.Until-now)
						}
					}
					if blocked == 0 {
						for _, f := range []*failures{pair, user} {
							f.Count = 0
							f.End = 0
							f.Seen = nil
						}
					}
				}
				if stage == "failure" {
					pair.add(now, p.PairMinutes, "", 0)
					user.add(now, p.PairMinutes, src.IP, p.IPs)
					ip.add(now, p.SourceMinutes, id, p.Accounts)
					block := func(f *failures, kind, level string, minutes int) {
						if f.Until > now {
							return
						}
						f.Until = now + int64(minutes)*60
						f.Count = 0
						f.End = 0
						f.Seen = nil
						ev := SecurityEvent{Kind: kind, UserID: id, Level: level, UntilAt: f.Until}
						if kind == "source" {
							ev.UserID = ""
						}
						events = append(events, ev)
					}
					if pair.Count >= p.Pair {
						pair.Strikes++
						m := p.LockMinutes
						if pair.Strikes >= p.Repeat {
							m = p.RepeatMinutes
						}
						block(pair, "pair", "medium", m)
					}
					if user.Count >= p.Account && len(user.Seen) >= p.IPs {
						block(user, "account", "high", p.LockMinutes)
					}
					if ip.Count >= p.Source && len(ip.Seen) >= p.Accounts {
						ip.Strikes++
						m := p.SourceLock
						if ip.Strikes >= p.SourceRepeat {
							m = 1440
						}
						block(ip, "source", "high", m)
					}
				}
			}
			for i, f := range state {
				if f.Count == 0 && f.Pending == 0 && f.Strikes == 0 && f.Until <= now {
					values[i] = ""
					continue
				}
				b, e := json.Marshal(f)
				if e != nil {
					return e
				}
				values[i] = string(b)
			}
			return nil
		})
	}
	convert := func(e error) error {
		var t *Throttled
		if errors.As(e, &t) {
			return t
		}
		return ErrUnavailable
	}
	if e = update("reserve"); e != nil {
		return false, convert(e)
	}
	valid, err := s.deps.Passwords.Verify(ctx, v.PasswordHash, password)
	stage := "failure"
	if err != nil {
		stage = "cancel"
	} else if valid && a.CanAuthenticate() {
		stage = "success"
	}
	if e = update(stage); e != nil {
		return false, convert(e)
	}
	if blocked > 0 {
		return false, &Throttled{blocked}
	}
	if stage == "failure" {
		s.Track(ctx, src, SecurityEvent{UserID: string(v.ID), Kind: "failed", Level: "low"})
	}
	var until int64
	for _, ev := range events {
		s.Track(ctx, src, ev)
		until = max(until, ev.UntilAt)
	}
	if until > 0 {
		return false, &Throttled{max(1, until-time.Now().Unix())}
	}
	return valid, err
}
