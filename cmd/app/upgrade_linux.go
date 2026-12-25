package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/mod/semver"
	"golang.org/x/sys/unix"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

const statePath = updatesDir + "/current.json"

// Keep the active directory and transition record in one atomic commit.
// 当前目录指针和任务阶段由同一次原子替换提交。
type journal struct {
	Build    buildInfo     `json:"build"`
	Pending  *buildInfo    `json:"pending,omitempty"`
	Current  string        `json:"current"`
	Previous string        `json:"previous,omitempty"`
	Jobs     []version.Job `json:"jobs"`
}

func printUpdateStatus(w io.Writer) error {
	data, err := os.ReadFile(statePath)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func (j *journal) save() error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(updatesDir, ".state-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), statePath); err != nil {
		return err
	}
	return syncBackupDirectory(updatesDir)
}

func (j *journal) phase(phase string) error {
	job := &j.Jobs[0]
	switch phase {
	case "failed", "success", "rolled_back":
		now := time.Now().UTC()
		job.Finished = &now
		j.Pending = nil
	}
	if phase == "success" {
		job.FailedAt = ""
	}
	if phase == "failed" && job.Phase == "backup" {
		job.Backup = ""
	}
	if phase == "failed" || phase == "rolled_back" || phase == "recovery" {
		job.FailedAt = job.Phase
	}
	job.Phase = phase
	if err := j.save(); err != nil {
		return err
	}
	return nil
}

// Prune only directories named in the journal, never data or backups.
// 只清理任务记录明确引用的旧程序目录，不涉及数据和备份。
func (j *journal) prune() {
	for _, job := range j.Jobs {
		if job.Finished != nil && job.ID != j.Current && job.ID != j.Previous {
			if err := os.RemoveAll(updatesDir + "/" + job.ID); err != nil {
				log.Printf("prune release: %v", err)
			}
		}
	}
}

func (j *journal) active() bool { return len(j.Jobs) > 0 && j.Jobs[0].Finished == nil }

func (j *journal) load(ctx context.Context) error {
	raw, err := os.ReadFile(statePath)
	if os.IsNotExist(err) {
		entries, err := os.ReadDir(updatesDir)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return errors.New("missing current.json in nonempty upgrade volume")
		}
		if err = copySeed(ctx, updatesDir+"/seed"); err != nil {
			return err
		}
		j.Current = "seed"
		j.Build, err = readBuild(updatesDir + "/seed")
		if err != nil {
			return err
		}
		return j.save()
	}
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, j); err != nil {
		return err
	}
	valid := regexp.MustCompile("^(seed|[a-f0-9]{32})$")
	if !valid.MatchString(j.Current) || (j.Previous != "" && !valid.MatchString(j.Previous)) {
		return errors.New("invalid current directory")
	}
	if build, err := readBuild(updatesDir + "/" + j.Current); err != nil || build != j.Build {
		return errors.New("active release does not match current.json")
	}
	for _, job := range j.Jobs {
		if !valid.MatchString(job.ID) || job.ID == "seed" {
			return errors.New("invalid job directory")
		}
	}
	if j.active() {
		switch j.Jobs[0].Phase {
		case "preparing", "draining", "backup", "preflight":
			return j.phase("failed")
		case "verifying", "recovery":
			job := j.Jobs[0]
			if job.Backup != "upgrade-"+job.ID || job.ID == j.Current || j.Pending == nil || job.From != j.Build.Version {
				return errors.New("inconsistent recovery state")
			}
			return nil
		default:
			return errors.New("unknown upgrade phase")
		}
	}
	return nil
}

type maintenanceGate struct {
	mu      sync.Mutex
	open    bool
	active  sync.WaitGroup
	handler http.Handler
}

func (g *maintenanceGate) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	if !g.open && r.URL.Path != "/livez" {
		g.mu.Unlock()
		w.Header().Set("Retry-After", "5")
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, "系统升级维护中，请稍后重试", 503)
		return
	}
	if r.URL.Path != "/livez" {
		g.active.Add(1)
		defer g.active.Done()
	}
	g.mu.Unlock()
	g.handler.ServeHTTP(w, r)
}
func (g *maintenanceGate) set(open bool) { g.mu.Lock(); g.open = open; g.mu.Unlock() }

type manager struct {
	journal
	config string
	cfg    config.Config
	pair   *services
	gate   maintenanceGate
}

func (m *manager) supported() bool {
	if m.cfg.Database.Driver != "sqlite" || m.cfg.Media.Driver != "local" {
		return false
	}
	for _, path := range []string{m.cfg.Database.Path, m.cfg.Media.LocalRoot} {
		abs, err := filepath.Abs(path)
		if err != nil || !strings.HasPrefix(abs, "/var/lib/knowledge-core/data/") {
			return false
		}
	}
	return true
}

func asUser(cmd *exec.Cmd, uid uint32) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: uid}}
}

func (m *manager) api(ctx context.Context, dir string, args ...string) *exec.Cmd {
	if m.config != "" {
		args = append(args, "--config", m.config)
	}
	cmd := exec.CommandContext(ctx, dir+"/api/knowledge-core", args...)
	asUser(cmd, 10001)
	cmd.Env = append(os.Environ(), "KNOWLEDGE_CORE_COMBINED=1", "KNOWLEDGE_CORE_CANDIDATE=0", "KNOWLEDGE_CORE_MANAGED=0")
	if m.supported() {
		cmd.Env = append(cmd.Env, "KNOWLEDGE_CORE_MANAGED=1")
	}
	return cmd
}

func webCommand(dir string) *exec.Cmd {
	cmd := exec.Command("node", "server.js")
	cmd.Dir = dir + "/web"
	cmd.Env = webEnvironment()
	asUser(cmd, 10002)
	return cmd
}

func initCache(dir string) error {
	cache := cacheDir + "/" + filepath.Base(dir)
	if err := os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	return os.Chown(cache, 10002, 10002)
}

func fetchProbe(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", webOrigin+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("probe %s returned %d", path, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4<<20))
}

func probeBuild(ctx context.Context, build buildInfo) error {
	var api struct{ Data buildInfo }
	var web buildInfo
	raw, err := fetchProbe(ctx, "/api/v1/version")
	if err != nil || json.Unmarshal(raw, &api) != nil || api.Data.Version != build.Version || api.Data.Commit != build.Commit[:7] {
		return errors.New("API version probe failed")
	}
	raw, err = fetchProbe(ctx, "/build-info.json")
	if err != nil || json.Unmarshal(raw, &web) != nil || web != build {
		return errors.New("Web version probe failed")
	}
	home, err := fetchProbe(ctx, "/")
	if err != nil {
		return err
	}
	asset := regexp.MustCompile(`"(/_next/static/[^"]+\.js[^"]*)"`).FindSubmatch(home)
	if len(asset) != 2 || !healthy(ctx, webOrigin+string(asset[1])) || !healthy(ctx, apiOrigin+"/readyz") {
		return errors.New("application probe failed")
	}
	return nil
}

// Boot Web alone before giving the candidate API access to the live database.
// 先单独试启 Web，再允许候选 API 接触实际数据库。
func (m *manager) preflight(ctx context.Context, dir string) error {
	if err := initCache(dir); err != nil {
		return err
	}
	web, err := startChild("Web", webCommand(dir))
	if err != nil {
		return err
	}
	defer web.stop(10 * time.Second)
	return waitReady(ctx, web, nil, webOrigin+"/build-info.json")
}

func (m *manager) start(ctx context.Context, dir string, candidate bool) (*os.File, error) {
	build, err := readBuild(dir)
	if err != nil {
		return nil, err
	}
	if err = initCache(dir); err != nil {
		return nil, err
	}
	api := m.api(context.Background(), dir, "--http-address=127.0.0.1", "--http-port=8081")
	var activate *os.File
	if candidate {
		read, write, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		defer read.Close()
		activate = write
		api.Stdin = read
		api.Env = append(api.Env, "KNOWLEDGE_CORE_CANDIDATE="+dir)
	}
	pair, err := startServices(ctx, api, webCommand(dir), apiOrigin, webOrigin)
	if err == nil && candidate {
		for i := 0; i < 3; i++ {
			if err = probeBuild(ctx, build); err == nil || ctx.Err() != nil {
				break
			}
		}
	}
	if err != nil {
		if activate != nil {
			activate.Close()
		}
		if pair != nil {
			pair.stop()
		}
		return nil, err
	}
	m.pair = pair
	return activate, nil
}

func (m *manager) backup(ctx context.Context, dir string) error {
	job := &m.Jobs[0]
	job.Backup = "upgrade-" + job.ID
	if err := m.phase("backup"); err != nil {
		return err
	}
	path := backupDir + "/" + job.Backup
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	backup := m.api(ctx, dir, "backup", "--destination", path)
	backup.Stderr = os.Stderr
	if err := backup.Run(); err != nil {
		return err
	}
	_, root, err := readBackupArchive(ctx, path)
	if err != nil {
		return err
	}
	return root.Close()
}

func (m *manager) schemaMatches(ctx context.Context, dir string) bool {
	path := m.cfg.Database.Path
	for _, ext := range []string{"-wal", "-journal"} {
		if stat, err := os.Stat(path + ext); !os.IsNotExist(err) && (err != nil || stat.Size() != 0) {
			return false
		}
	}
	_, pool, err := database.OpenSQLiteSnapshot(ctx, path)
	if err != nil {
		return false
	}
	defer pool.Close()
	return checkSchema(ctx, pool, dir)
}
func checkSchema(ctx context.Context, pool *sql.DB, dir string) bool {
	want, err := releaseMigrations(dir)
	if err != nil {
		return false
	}
	rows, err := pool.QueryContext(ctx, "SELECT name,checksum FROM schema_migrations")
	if err != nil {
		return false
	}
	defer rows.Close()
	actual := map[string]string{}
	for rows.Next() {
		var name, hash string
		if rows.Scan(&name, &hash) != nil {
			return false
		}
		actual[name] = hash
	}
	return rows.Err() == nil && maps.Equal(want, actual)
}

func (m *manager) verify(ctx context.Context, compatible bool) error {
	job := m.Jobs[0]
	dir := updatesDir + "/" + job.ID
	old := updatesDir + "/" + m.Current
	info, err := readBuild(dir)
	if err != nil || info.Version != job.Version || (m.Pending != nil && *m.Pending != info) {
		return errors.New("invalid staged release")
	}
	if stat, err := os.Stat(m.cfg.Database.Path); err != nil || !stat.Mode().IsRegular() || stat.Size() == 0 {
		return errors.New("missing database during activation")
	}
	m.Pending = &info
	if err := m.phase("verifying"); err != nil {
		return err
	}
	activate, err := m.start(ctx, dir, true)
	if err != nil {
		log.Printf("candidate failed: %v", err)

		if ctx.Err() != nil {
			return ctx.Err()
		}
		if compatible && m.schemaMatches(ctx, old) {
			if _, err = m.start(ctx, old, false); err == nil {
				build, _ := readBuild(old)
				if probeBuild(ctx, build) == nil {
					return m.phase("rolled_back")
				}
				m.pair.stop()
				m.pair = nil
			}
		}
		if err = m.phase("recovery"); err != nil {
			return err
		}
		log.Print("manual recovery required; inspect launcher --status")
		<-ctx.Done()
		return ctx.Err()
	}
	defer activate.Close()
	m.Previous, m.Current = m.Current, job.ID
	m.Build = info
	if err = m.phase("success"); err != nil {
		return err
	}
	_, err = activate.Write([]byte{1})
	return err
}

func (m *manager) upgrade(ctx context.Context, compatible bool) error {
	if err := m.checkConfig(); err != nil {
		log.Printf("configuration changed: %v", err)
		if m.pair == nil {
			return err
		}
		return m.phase("failed")
	}
	if err := m.phase("draining"); err != nil {
		return err
	}
	m.gate.set(false)
	drained := make(chan struct{})
	go func() { m.gate.active.Wait(); close(drained) }()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-drained:
	case <-time.After(15 * time.Second):
		return errors.New("gateway drain timed out")
	}
	var err error
	if m.pair != nil {
		err = m.pair.stop()
		m.pair = nil
	}
	old := updatesDir + "/" + m.Current
	if err == nil {
		err = m.backup(ctx, old)
	}
	if err == nil && !m.schemaMatches(ctx, old) {
		err = errors.New("source migration history mismatch")
	}
	if err == nil {
		if err = m.phase("preflight"); err != nil {
			return err
		}
		err = m.preflight(ctx, updatesDir+"/"+m.Jobs[0].ID)
	}
	if err != nil {
		log.Printf("upgrade aborted before switching: %v", err)
		if err = m.phase("failed"); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, err = m.start(ctx, old, false)
		return err
	}
	return m.verify(ctx, compatible)
}

func (m *manager) accept(req version.Request) (version.Reply, bool, error) {
	reply := version.Reply{Jobs: m.Jobs}
	if req.Actor == "" {
		return reply, false, nil
	}
	if m.active() {
		reply.Conflict = m.Jobs[0].Target != req.Target
		return reply, false, nil
	}
	_, err := readBuild(updatesDir + "/" + m.Current)
	if err != nil {
		return reply, false, err
	}
	if !m.supported() || req.Version == "" || len(req.ManifestSHA256) != 64 || len(req.Actor) > 128 {
		reply.Conflict = true
		return reply, false, nil
	}
	if err := m.begin(req.Actor, req.Target); err != nil {
		return reply, false, err
	}
	return version.Reply{Jobs: m.Jobs}, true, nil
}

func (m *manager) begin(actor string, target version.Target) error {
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	job := version.Job{ID: fmt.Sprintf("%x", id), Target: target, Actor: actor, From: m.Build.Version, Started: time.Now().UTC(), Phase: "preparing"}
	m.Jobs = append([]version.Job{job}, m.Jobs[:min(9, len(m.Jobs))]...)
	return m.save()
}

// Only a newer panel image can supersede a persisted release. Do not repeat
// a failed migration on every restart or downgrade a newer in-app update.
// 仅使用更高版本的面板镜像，避免重启时重复失败的迁移或降级后台已安装的版本。
func (j *journal) needsPanelImage(target string) bool {
	if !semver.IsValid(target) || semver.Prerelease(target) != "" || semver.Compare(target, j.Build.Version) <= 0 {
		return false
	}
	for _, job := range j.Jobs {
		if job.Actor == "1panel" && job.Version == target && job.From == j.Build.Version {
			return false
		}
	}
	return true
}

func (m *manager) startInstalled(ctx context.Context) error {
	target := os.Getenv("KNOWLEDGE_CORE_PANEL_IMAGE")
	old := updatesDir + "/" + m.Current
	if m.needsPanelImage(target) {
		image, err := readBuild(seedDir)
		if err != nil || image.Version != target {
			return errors.New("panel template does not match image")
		}
		if err = m.begin("1panel", version.Target{Version: target}); err != nil {
			return err
		}
		compatible, err := m.stageImage(ctx, old)
		if err == nil {
			return m.upgrade(ctx, compatible)
		}
		log.Printf("panel image preparation failed: %v", err)
		if err = m.phase("failed"); err != nil {
			return err
		}
	}
	_, err := m.start(ctx, old, false)
	return err
}

func (m *manager) stageImage(ctx context.Context, old string) (bool, error) {
	before, err := releaseMigrations(old)
	if err != nil {
		return false, err
	}
	after, err := releaseMigrations(seedDir)
	if err != nil {
		return false, err
	}
	for name, hash := range before {
		if after[name] != hash {
			return false, errors.New("applied migration changed")
		}
	}
	if err = copySeed(ctx, updatesDir+"/"+m.Jobs[0].ID); err != nil {
		return false, err
	}
	return maps.Equal(before, after), m.precheck(ctx)
}

func (m *manager) precheck(ctx context.Context) error {
	var size int64
	for _, path := range []string{m.cfg.Database.Path, m.cfg.Media.LocalRoot} {
		err := filepath.WalkDir(path, func(_ string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err = ctx.Err(); err != nil {
				return err
			}
			if d.Type().IsRegular() {
				info, err := d.Info()
				if err != nil {
					return err
				}
				size += info.Size()
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := checkSpace(backupDir, size); err != nil {
		return err
	}
	return checkSpace(filepath.Dir(m.cfg.Database.Path), size)
}

type controlCall struct {
	req   version.Request
	reply chan version.Reply
}

func serveControl(ctx context.Context, l net.Listener, calls chan<- controlCall) {
	defer close(calls)
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		func() {
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			call := controlCall{reply: make(chan version.Reply, 1)}
			if json.NewDecoder(io.LimitReader(conn, 2048)).Decode(&call.req) != nil {
				return
			}
			select {
			case calls <- call:
			case <-ctx.Done():
				return
			}
			select {
			case reply := <-call.reply:
				json.NewEncoder(conn).Encode(reply)
			case <-ctx.Done():
			}
		}()
	}
}

func (m *manager) run(ctx context.Context, retry bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer func() {
		if m.pair != nil {
			m.pair.stop()
		}
	}()
	m.gate.handler = gateway(apiOrigin, webOrigin)
	server := &http.Server{Addr: ":3000", Handler: &m.gate, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second}
	defer server.Close()
	failure := make(chan error, 1)
	go func() { failure <- server.ListenAndServe(); cancel() }()
	if m.active() {
		job := m.Jobs[0]
		if job.Phase == "recovery" && !retry {
			<-ctx.Done()
			return ctx.Err()
		}
		_, root, err := readBackupArchive(ctx, backupDir+"/"+job.Backup)
		if err != nil {
			return err
		}
		root.Close()
		if err = m.verify(ctx, false); err != nil {
			return err
		}
	} else if err := m.startInstalled(ctx); err != nil {
		return err
	}
	calls := make(chan controlCall)
	os.Remove(version.ControlSocket)
	listener, err := net.Listen("unix", version.ControlSocket)
	if err != nil {
		return err
	}
	defer listener.Close()
	if err = os.Chmod(version.ControlSocket, 0660); err != nil {
		return err
	}
	if err = os.Chown(version.ControlSocket, 0, 10001); err != nil {
		return err
	}
	go serveControl(ctx, listener, calls)
	m.gate.set(true)
	type prepared struct {
		compatible bool
		err        error
	}
	ready := make(chan prepared, 1)
	var preparing sync.WaitGroup
	defer func() { cancel(); preparing.Wait() }()
	for {
		select {
		case <-ctx.Done():
			drain, end := context.WithTimeout(context.Background(), 10*time.Second)
			defer end()
			server.Shutdown(drain)
			select {
			case err := <-failure:
				return err
			default:
				return nil
			}
		case <-m.pair.api.done:
			return m.pair.api.exited()
		case <-m.pair.web.done:
			return m.pair.web.exited()
		case call, ok := <-calls:
			if !ok {
				return errors.New("control listener failed")
			}
			reply, begin, err := m.accept(call.req)
			if err != nil {
				return err
			}
			reply.Jobs = slices.Clone(reply.Jobs)
			call.reply <- reply
			if begin {
				job, old := m.Jobs[0], updatesDir+"/"+m.Current
				preparing.Go(func() {
					prepare, end := context.WithTimeout(ctx, 20*time.Minute)
					defer end()
					compatible, err := prepareRelease(prepare, old, job)
					if err == nil {
						err = m.precheck(prepare)
					}
					ready <- prepared{compatible, err}
				})
			}
		case result := <-ready:
			if result.err != nil {
				log.Printf("release preparation failed: %v", result.err)
				if err := m.phase("failed"); err != nil {
					return err
				}
				m.prune()
			} else {
				if err := m.upgrade(ctx, result.compatible); err != nil {
					return err
				}
				m.gate.set(true)
				m.prune()
			}
		}
	}
}

func runManaged(ctx context.Context, configPath string, retry bool) error {
	if os.Geteuid() != 0 {
		return errors.New("managed launcher requires container root for privilege separation")
	}
	cfg, err := loadManagedConfig(configPath)
	if err != nil {
		return err
	}
	m := &manager{config: configPath, cfg: cfg}
	mounts, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		return err
	}
	for _, dir := range []string{updatesDir, backupDir, "/var/lib/knowledge-core/data"} {
		mounted := false
		for line := range strings.SplitSeq(string(mounts), "\n") {
			fields := strings.Fields(line)
			if len(fields) > 5 && fields[4] == dir && !strings.Contains(line, " - tmpfs ") {
				mounted = true
				break
			}
		}
		if !mounted {
			return fmt.Errorf("missing persistent mount: %s", dir)
		}
	}
	lock, err := os.Open(updatesDir)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = unix.Flock(int(lock.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return err
	}
	info, err := lock.Stat()
	if err != nil || info.Sys().(*syscall.Stat_t).Uid != 0 || info.Mode().Perm()&0022 != 0 {
		return errors.New("upgrade volume must be root-owned and protected")
	}
	if !m.supported() {
		if _, err = os.Stat(statePath); !os.IsNotExist(err) {
			return errors.New("cannot switch storage on an existing managed release volume")
		}
		if err = os.Chown(cacheDir, 10002, 10002); err != nil {
			return err
		}
		return supervise(ctx, m.api(context.Background(), seedDir, "--http-address=127.0.0.1", "--http-port=8081"), webCommand(seedDir), apiOrigin, webOrigin, ":3000")
	}
	// The volume lock excludes any live producer of unfinished staging directories.
	// 持有版本卷独占锁时，不会有其他进程继续写入未完成的暂存目录。
	entries, err := os.ReadDir(updatesDir)
	if err != nil {
		return err
	}
	temporary := regexp.MustCompile(`^\.(stage|state|archive)-[0-9]+$`)
	for _, entry := range entries {
		if temporary.MatchString(entry.Name()) {
			if err = os.RemoveAll(updatesDir + "/" + entry.Name()); err != nil {
				return err
			}
		}
	}
	if err = m.load(ctx); err != nil {
		return err
	}
	m.prune()
	err = m.run(ctx, retry)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func loadManagedConfig(configPath string) (config.Config, error) {
	opts := appoptions.NewOptions()
	cmd := &cobra.Command{}
	opts.AddFlags(cmd)
	if configPath != "" {
		if err := cmd.Flags().Set("config", configPath); err != nil {
			return config.Config{}, err
		}
	}
	cfg, _, err := opts.Load(cmd)
	return cfg, err
}

func (m *manager) checkConfig() error {
	cfg, err := loadManagedConfig(m.config)
	if err != nil {
		return err
	}
	if cfg.Database.Driver != m.cfg.Database.Driver || cfg.Database.Path != m.cfg.Database.Path || cfg.Media.Driver != m.cfg.Media.Driver || cfg.Media.LocalRoot != m.cfg.Media.LocalRoot {
		return errors.New("storage configuration changed")
	}
	return nil
}
