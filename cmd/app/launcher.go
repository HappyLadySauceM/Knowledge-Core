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
	command := &cobra.Command{
		Use:   "launcher",
		Short: "Run the combined API and Web container",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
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
			proxy.ServeHTTP(w, r)
		}
	})
}

// supervise drains the gateway before stopping Web and finally the API.
// supervise 先排空入口请求，再依次停止 Web 和 API。
func supervise(ctx context.Context, apiCmd, webCmd *exec.Cmd, apiURL, webURL, addr string) error {
	api, err := startChild("API", apiCmd)
	if err != nil {
		return err
	}
	defer api.stop(20 * time.Second)
	if err := waitReady(ctx, api, nil, apiURL+"/readyz"); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
	web, err := startChild("Web", webCmd)
	if err != nil {
		return err
	}
	defer web.stop(10 * time.Second)
	if err := waitReady(ctx, web, api.done, webURL+"/api/v1/version"); err != nil {
		if ctx.Err() != nil {
			return nil
		}
		return err
	}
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
