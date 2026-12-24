package version

import (
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"
)

const latestRelease = "https://api.github.com/repos/HappyLadySauceM/Knowledge-Core/releases/latest"
const releaseAssets = "https://github.com/HappyLadySauceM/Knowledge-Core/releases/download/"
const releaseKey = "/opt/knowledge-core/seed/release.pub"

var stableVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
var digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
var commitPattern = regexp.MustCompile(`^[a-f0-9]{40}$`)

// Release contains signed metadata for a single stable archive.
// Release 保存单个稳定发行包的已签名元数据。
type Release struct {
	ManifestSHA256     string `json:"manifest_sha256"`
	RollbackCompatible bool   `json:"rollback_compatible"`
	Migrations         struct {
		SQLite []struct {
			Name   string `json:"name"`
			SHA256 string `json:"sha256"`
		} `json:"sqlite"`
	} `json:"migrations"`
	SourceBranch string    `json:"source_branch"`
	Version      string    `json:"version"`
	Commit       string    `json:"commit"`
	PublishedAt  time.Time `json:"published_at"`
	Notes        string    `json:"notes"`
	Platform     string    `json:"platform"`
	Runtime      string    `json:"runtime"`
	MinLauncher  int       `json:"min_launcher"`
	MinVersion   string    `json:"min_version"`
	Archive      string    `json:"archive"`
	Size         int64     `json:"size"`
	SHA256       string    `json:"sha256"`
}

// UpdateStatus keeps the last trusted release separate from the latest attempt.
// UpdateStatus 将最近一次可信结果与本次检查状态分开保存。
type UpdateStatus struct {
	Current    Info       `json:"current"`
	State      string     `json:"state"`
	Checking   bool       `json:"checking"`
	CheckedAt  *time.Time `json:"checked_at,omitempty"`
	VerifiedAt *time.Time `json:"verified_at,omitempty"`
	Latest     *Release   `json:"latest,omitempty"`
	Managed    bool       `json:"managed"`
	Jobs       []Job      `json:"jobs,omitempty"`
	Combined   bool       `json:"combined"`
}

// Checker shares one bounded check between the scheduler and administrator.
// Checker 供定时任务与站主共用，限制同一时间仅运行一次检查。
type Checker struct {
	mu     sync.Mutex
	status UpdateStatus
	key    *ecdsa.PublicKey
	client *http.Client
}

// NewChecker loads only deployment-provided settings. Missing trust roots disable networking.
// NewChecker 仅读取部署配置，缺少信任公钥时关闭联网。
func NewChecker() *Checker {
	c := &Checker{status: UpdateStatus{
		Current:  Current(),
		State:    "unchecked",
		Combined: os.Getenv("KNOWLEDGE_CORE_COMBINED") == "1",
	}}
	if strings.EqualFold(os.Getenv("KNOWLEDGE_CORE_UPDATE_CHECK"), "false") {
		c.status.State = "disabled"
		return c
	}
	path := os.Getenv("KNOWLEDGE_CORE_UPDATE_PUBLIC_KEY")
	if path == "" {
		path = releaseKey
	}
	data, err := os.ReadFile(path)
	block, _ := pem.Decode(data)
	if err == nil && block != nil {
		parsed, _ := x509.ParsePKIXPublicKey(block.Bytes)
		c.key, _ = parsed.(*ecdsa.PublicKey)
	}
	if c.key == nil {
		c.status.State = "missing_key"
		return c
	}
	c.client = &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		u := req.URL
		if len(via) != 1 || via[0].URL.Host != "github.com" || u.Scheme != "https" || u.Host != "release-assets.githubusercontent.com" || u.User != nil {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	return c
}

// Status returns a snapshot without triggering network access.
// Status 返回当前快照，不触发网络访问。
func (c *Checker) Status() UpdateStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.status
}

// Check refreshes metadata at most once per minute, keeping the last valid result on failure.
// Check 每分钟最多刷新一次，失败时保留上一次有效结果。
func (c *Checker) Check(ctx context.Context) UpdateStatus {
	c.mu.Lock()
	if c.client == nil || c.status.Checking || (c.status.CheckedAt != nil && time.Since(*c.status.CheckedAt) < time.Minute) {
		defer c.mu.Unlock()
		return c.status
	}
	c.status.Checking = true
	c.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	release, state := c.fetch(ctx)

	now := time.Now().UTC()
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status.Checking = false
	c.status.CheckedAt = &now
	c.status.State = state
	if release != nil {
		c.status.Latest = release
		c.status.VerifiedAt = &now
	}
	return c.status
}

func (c *Checker) read(ctx context.Context, endpoint string) ([]byte, int) {
	data, code := c.readOnce(ctx, endpoint)
	if ctx.Err() == nil && (code == 0 || code >= 500) {
		return c.readOnce(ctx, endpoint)
	}
	return data, code
}

func (c *Checker) readOnce(ctx context.Context, endpoint string) ([]byte, int) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode
	}
	const limit = 64 << 10
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(b) > limit {
		return nil, 0
	}
	return b, resp.StatusCode
}

func (c *Checker) fetch(ctx context.Context) (*Release, string) {
	source, code := c.read(ctx, latestRelease)
	if code == 404 {
		return nil, "no_release"
	}
	if code != 200 {
		return nil, "unavailable"
	}
	var latest struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	if json.Unmarshal(source, &latest) != nil || latest.Draft || latest.Prerelease {
		return nil, "invalid_manifest"
	}
	target := latest.Tag
	if !stableVersion.MatchString(target) || !semver.IsValid(target) {
		return nil, "invalid_manifest"
	}
	base := releaseAssets + target + "/"
	raw, code := c.read(ctx, base+"manifest.json")
	if code == 404 {
		return nil, "no_manifest"
	}
	if code != 200 {
		return nil, "unavailable"
	}
	data, code := c.read(ctx, base+"manifest.sig")
	if code != 200 {
		return nil, "unavailable"
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(data)))
	sum := sha256.Sum256(raw)
	if err != nil || !ecdsa.VerifyASN1(c.key, sum[:], sig) {
		return nil, "invalid_signature"
	}
	var r Release
	if json.Unmarshal(raw, &r) != nil || r.SourceBranch != "main" || r.Version != target ||
		!commitPattern.MatchString(r.Commit) || r.PublishedAt.IsZero() || !semver.IsValid(r.MinVersion) || r.MinLauncher < 1 ||
		r.Size <= 0 || r.Size >= 2<<30 || !digestPattern.MatchString(r.SHA256) ||
		r.Runtime == "" || r.Archive != "knowledge-core-"+r.Version+"-linux-amd64.tar.gz" || r.Platform != "linux/amd64" {
		return nil, "invalid_manifest"
	}
	r.ManifestSHA256 = hex.EncodeToString(sum[:])
	if semver.Compare(r.Version, c.status.Current.Version) <= 0 {
		return &r, "current"
	}
	if !c.status.Combined || runtime.GOOS+"/"+runtime.GOARCH != r.Platform || r.Runtime != "node24-musl" ||
		r.MinLauncher > 2 || (r.MinLauncher < 2 && os.Getenv("KNOWLEDGE_CORE_MANAGED") == "1") || semver.Compare(c.status.Current.Version, r.MinVersion) < 0 {
		return &r, "external"
	}
	return &r, "available"
}

// Start runs periodic checks until cancellation and returns a blocking shutdown function.
// Start 启动定时检查，返回取消并等待任务退出的函数。
func (c *Checker) Start(parent context.Context) func() {
	if c.client == nil {
		return func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	go func() {
		defer close(done)
		delay := time.Duration(0)
		retry := time.Hour
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay + rand.N(5*time.Minute)):
				status := c.Check(ctx)
				delay = 24 * time.Hour
				if status.State == "unavailable" {
					delay = retry
					retry = min(24*time.Hour, 2*retry)
				} else {
					retry = time.Hour
				}
			}
		}
	}()
	return func() { cancel(); <-done }
}

// Download revalidates the selected release using the launcher's own trust root and active version.
// Download 由启动器使用自身信任根和实际运行版本重新验证所选发行包。
func Download(ctx context.Context, current string, target Target, file *os.File) (*Release, error) {
	c := NewChecker()
	c.status.Current.Version = current
	c.status.Combined = true
	status := c.Check(ctx)
	if !status.Matches(target) {
		return nil, errors.New("release no longer available or trusted: " + status.State)
	}
	r := status.Latest
	if r.MinLauncher != 2 {
		return nil, errors.New("release lacks candidate activation protocol")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseAssets+r.Version+"/"+r.Archive, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, errors.New("archive download failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.New("archive unavailable")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, hash), io.LimitReader(resp.Body, r.Size+1))
	if err != nil || n != r.Size || hex.EncodeToString(hash.Sum(nil)) != r.SHA256 {
		return nil, errors.New("archive integrity check failed")
	}
	return r, nil
}
