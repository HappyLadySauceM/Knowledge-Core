package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

func TestUnpackRelease(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind byte
		ok   bool
	}{
		{"web/server.js", tar.TypeReg, true}, {"web/../api", tar.TypeReg, false}, {"/api", tar.TypeReg, false}, {"web/cache", tar.TypeSymlink, false}, {"api/binary", tar.TypeLink, false}, {"current.json", tar.TypeReg, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			z := gzip.NewWriter(&b)
			w := tar.NewWriter(z)
			for _, h := range []*tar.Header{{Name: "web/", Typeflag: tar.TypeDir}, {Name: "api/", Typeflag: tar.TypeDir}, {Name: tc.name, Typeflag: tc.kind, Mode: 06777}} {
				if err := w.WriteHeader(h); err != nil {
					t.Fatal(err)
				}
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			if err := z.Close(); err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			if err := unpackRelease(t.Context(), &b, dir); (err == nil) != tc.ok {
				t.Fatalf("unexpected result %v", err)
			}
			if tc.ok {
				info, err := os.Stat(dir + "/" + tc.name)
				if err != nil || info.Mode() != 0755 {
					t.Fatal("unsafe mode", err)
				}
			}
		})
	}
}

func TestActiveUpgrade(t *testing.T) {
	target := version.Target{Version: "v2.0.0", ManifestSHA256: "digest"}
	m := manager{journal: journal{Jobs: []version.Job{{ID: "a", Target: target, Phase: "preparing"}}}}
	for _, digest := range []string{"digest", "other"} {
		target.ManifestSHA256 = digest
		reply, begin, err := m.accept(version.Request{Target: target, Actor: "owner"})
		if err != nil || begin || reply.Conflict != (digest != "digest") || reply.Jobs[0].ID != "a" {
			t.Fatal("incorrect duplicate handling", reply, err)
		}
	}
}

func TestMaintenanceGate(t *testing.T) {
	g := maintenanceGate{handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })}
	for _, path := range []string{"/", "/readyz", "/api/v1/admin/updates/install", "/livez"} {
		res := httptest.NewRecorder()
		g.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if path == "/livez" {
			if res.Code != 200 {
				t.Fatal("liveness blocked")
			}
		} else if res.Code != 503 || res.Header().Get("Retry-After") == "" {
			t.Fatal("gateway open", path)
		}
	}
	g.set(true)
	res := httptest.NewRecorder()
	g.ServeHTTP(res, httptest.NewRequest("GET", "/", nil))
	if res.Code != 200 {
		t.Fatal("gateway still closed")
	}
}

func TestPanelImagePriority(t *testing.T) {
	j := journal{Build: buildInfo{Version: "v2.3.0"}}
	for _, v := range []string{"", "v2.2.9", "v2.3.0", "v2.4.0-rc.1", "latest"} {
		if j.needsPanelImage(v) {
			t.Errorf("unexpected image activation %s", v)
		}
	}
	if !j.needsPanelImage("v2.10.0") {
		t.Fatal("newer stable image was ignored")
	}
	j.Jobs = []version.Job{{Actor: "1panel", Target: version.Target{Version: "v2.10.0"}, From: "v2.3.0", Phase: "failed"}}
	if j.needsPanelImage("v2.10.0") || !j.needsPanelImage("v2.10.1") {
		t.Fatal("retry policy did not distinguish image versions")
	}
}
