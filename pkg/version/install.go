package version

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"time"
)

// ControlSocket is accessible only to the API and launcher.
// ControlSocket 仅供 API 和启动器访问。
const ControlSocket = "/run/knowledge-core.sock"

type Target struct {
	Version        string `json:"version"`
	ManifestSHA256 string `json:"manifest_sha256"`
}

type Job struct {
	Target
	ID       string     `json:"id"`
	Actor    string     `json:"actor"`
	From     string     `json:"from"`
	Phase    string     `json:"phase"`
	FailedAt string     `json:"failed_at,omitempty"`
	Backup   string     `json:"backup,omitempty"`
	Started  time.Time  `json:"started"`
	Finished *time.Time `json:"finished,omitempty"`
}

type Request struct {
	Target
	Actor string `json:"actor"`
}

type Reply struct {
	Jobs     []Job `json:"jobs"`
	Conflict bool  `json:"conflict"`
}

// Matches excludes stale results retained after a failed refresh.
// Matches 排除刷新失败后保留的旧检查结果。
func (s UpdateStatus) Matches(t Target) bool {
	return s.State == "available" && !s.Checking && s.Latest != nil && s.Latest.Version == t.Version && t.ManifestSHA256 != "" && s.Latest.ManifestSHA256 == t.ManifestSHA256
}

// Control sends one bounded request. An empty request only reads recent jobs.
// Control 发送一次限时请求，空请求仅读取近期任务。
func Control(ctx context.Context, req Request) (Reply, error) {
	var reply Reply
	if os.Getenv("KNOWLEDGE_CORE_MANAGED") != "1" {
		return reply, errors.New("unmanaged deployment")
	}
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "unix", ControlSocket)
	if err != nil {
		return reply, err
	}
	defer conn.Close()
	if err = conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return reply, err
	}
	if err = json.NewEncoder(conn).Encode(req); err != nil {
		return reply, err
	}
	err = json.NewDecoder(conn).Decode(&reply)
	return reply, err
}
