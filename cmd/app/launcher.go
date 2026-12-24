package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

const (
	apiOrigin = "http://127.0.0.1:8081"
	webOrigin = "http://127.0.0.1:3001"
	seedDir   = "/opt/knowledge-core/seed"
)

func newLauncherCommand() *cobra.Command {
	var config string
	var managed, status, retry bool
	command := &cobra.Command{
		Use:   "launcher",
		Short: "Run the combined API and Web container",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if status {
				return printUpdateStatus(cmd.OutOrStdout())
			}
			if managed {
				return runManaged(cmd.Context(), config, retry)
			}
			if retry || os.Geteuid() == 0 {
				return errors.New("privileged container requires --managed")
			}
			api := exec.Command(seedDir+"/api/knowledge-core", "--http-address=127.0.0.1", "--http-port=8081")
			api.Env = append(os.Environ(), "KNOWLEDGE_CORE_COMBINED=1")
			if config != "" {
				api.Args = append(api.Args, "--config", config)
			}
			web := exec.Command("node", "server.js")
			web.Dir = seedDir + "/web"
			web.Env = webEnvironment()
			return supervise(cmd.Context(), api, web, apiOrigin, webOrigin, ":3000")
		},
	}
	command.Flags().BoolVar(&managed, "managed", false, "Enable persistent application upgrades")
	command.Flags().BoolVar(&status, "status", false, "Print persistent upgrade state")
	command.Flags().BoolVar(&retry, "retry", false, "Retry verification after manual repair")
	command.Flags().StringVar(&config, "config", "", "API configuration file")
	return command
}

func webEnvironment() []string {
	env := []string{"NODE_ENV=production", "HOSTNAME=127.0.0.1", "PORT=3001", "KNOWLEDGE_CORE_API_ORIGIN=" + apiOrigin}
	for _, key := range []string{"PATH", "TZ", "LANG", "KNOWLEDGE_CORE_WEB_ORIGIN"} {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

type childProcess struct {
	name string
	cmd  *exec.Cmd
	done chan struct{}
	err  error
}

func startChild(name string, cmd *exec.Cmd) (*childProcess, error) {
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}
	child := &childProcess{name: name, cmd: cmd, done: make(chan struct{})}
	go func() {
		child.err = cmd.Wait()
		close(child.done)
	}()
	return child, nil
}

func (p *childProcess) stop(timeout time.Duration) {
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-p.done:
	case <-time.After(timeout):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
}

func (p *childProcess) exited() error {
	return fmt.Errorf("%s exited unexpectedly: %v", p.name, p.err)
}

var probeClient = &http.Client{
	Timeout:       2 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func healthy(ctx context.Context, endpoint string) bool {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return false
	}
	resp, err := probeClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, err = io.Copy(io.Discard, resp.Body)
	return err == nil && resp.StatusCode == http.StatusOK
}

func waitReady(ctx context.Context, child *childProcess, peerDone <-chan struct{}, endpoint string) error {
	deadline, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-deadline.Done():
			return fmt.Errorf("wait for %s: %w", child.name, deadline.Err())
		case <-peerDone:
			return errors.New("API exited during Web startup")
		case <-child.done:
			return child.exited()
		case <-tick.C:
			if healthy(deadline, endpoint) {
				return nil
			}
		}
	}
}

func gateway(api, web string) http.Handler {
	backend, _ := url.Parse(api)
	direct := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(backend)
		r.Out.Host = r.In.Host
		r.Out.Header.Del("X-Real-IP")
		// Append the actual peer. Gin walks this chain only through configured trusted hops.
		// 追加真实连接对端，Gin 仅沿已配置的可信代理链解析。
		r.Out.Header["X-Forwarded-For"] = r.In.Header.Values("X-Forwarded-For")
		r.SetXForwarded()
	}}
	target, _ := url.Parse(web)
	proxy := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host
	}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/livez":
			w.WriteHeader(http.StatusOK)
		case "/readyz":
			w.Header().Set("Cache-Control", "no-store")
			if !healthy(r.Context(), api+"/readyz") || !healthy(r.Context(), web+"/api/v1/version") {
				http.Error(w, "not ready", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		default:
			if strings.HasPrefix(r.URL.Path, "/api/v1/") {
				direct.ServeHTTP(w, r)
				return
			}
			proxy.ServeHTTP(w, r)
		}
	})
}

type services struct{ api, web *childProcess }

func (s *services) stop() error {
	s.web.stop(10 * time.Second)
	s.api.stop(20 * time.Second)
	// Next exits with 128 + SIGTERM after handling graceful shutdown.
	// Next 处理正常停止信号后以 128 + SIGTERM 退出。
	if s.web.cmd.ProcessState.ExitCode() == 143 {
		return s.api.err
	}
	return errors.Join(s.api.err, s.web.err)
}

func startServices(ctx context.Context, apiCmd, webCmd *exec.Cmd, apiURL, webURL string) (*services, error) {
	api, err := startChild("API", apiCmd)
	if err != nil {
		return nil, err
	}
	if err = waitReady(ctx, api, nil, apiURL+"/readyz"); err != nil {
		api.stop(20 * time.Second)
		return nil, err
	}
	web, err := startChild("Web", webCmd)
	if err != nil {
		api.stop(20 * time.Second)
		return nil, err
	}
	pair := &services{api, web}
	if err = waitReady(ctx, web, api.done, webURL+"/api/v1/version"); err != nil {
		pair.stop()
		return nil, err
	}
	return pair, nil
}

// supervise drains the gateway before stopping Web and finally the API.
// supervise 先排空入口请求，再依次停止 Web 和 API。
func supervise(ctx context.Context, apiCmd, webCmd *exec.Cmd, apiURL, webURL, addr string) error {
	pair, err := startServices(ctx, apiCmd, webCmd, apiURL, webURL)
	if err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	defer pair.stop()
	api, web := pair.api, pair.web
	server := &http.Server{
		Addr:              addr,
		Handler:           gateway(apiURL, webURL),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	failure := make(chan error, 1)
	go func() { failure <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
	case <-api.done:
		err = api.exited()
	case <-web.done:
		err = web.exited()
	case err = <-failure:
	}
	drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if server.Shutdown(drain) != nil {
		_ = server.Close()
	}
	return err
}
