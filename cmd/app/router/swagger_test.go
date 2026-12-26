package router

import (
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/api/swagger/docs"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
)

// TestSwaggerRoutes compares the served contract with Gin, including conditional owner routes.
// TestSwaggerRoutes 将实际提供的文档与 Gin 路由比对，覆盖按配置注册的站主接口。
func TestSwaggerRoutes(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "swagger.db")
	cfg.Swagger.Enabled = false
	service, err := svc.NewServiceContext(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	routes, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	type parameter struct {
		In     string
		Schema struct {
			Ref string `json:"$ref"`
		}
	}
	type operation struct {
		Parameters []parameter
		Consumes   []string
	}
	var spec struct {
		Paths       map[string]map[string]operation
		Definitions map[string]struct{ Properties map[string]json.RawMessage }
	}
	document := docs.SwaggerInfo.ReadDoc()
	if err = json.Unmarshal([]byte(document), &spec); err != nil {
		t.Fatal(err)
	}
	for _, ref := range regexp.MustCompile(`"\$ref"\s*:\s*"#/definitions/([^"]+)"`).FindAllStringSubmatch(document, -1) {
		if _, exists := spec.Definitions[ref[1]]; !exists {
			t.Errorf("undefined Swagger schema: %s", ref[1])
		}
	}
	for name := range spec.Definitions {
		if name != "common.BaseResponse" && !strings.HasPrefix(name, "v1.") {
			t.Errorf("non-HTTP model in Swagger: %s", name)
		}
	}
	expectedBodies := map[string]string{
		"POST /api/v1/blog/articles/{slug}/comments": "v1.CommentRequest",
		"PATCH /api/v1/admin/comments/{id}":          "v1.ModerateCommentRequest",
		"PUT /api/v1/admin/ai/settings":              "v1.AISettingsRequest",
		"PUT /api/v1/users/me/profile":               "v1.ProfileUpdateRequest",
	}
	param := regexp.MustCompile(`:([a-zA-Z0-9_]+)`)
	for _, route := range routes.Engine.Routes() {
		path := param.ReplaceAllString(route.Path, "{$1}")
		method := strings.ToLower(route.Method)
		op, ok := spec.Paths[path][method]
		if !ok {
			t.Errorf("undocumented route: %s %s", method, path)
			continue
		}
		delete(spec.Paths[path], method)
		var body string
		for _, p := range op.Parameters {
			if p.In != "body" || path == "/api/v1/mcp" || strings.HasSuffix(path, "/bytes") {
				continue
			}
			name := strings.TrimPrefix(p.Schema.Ref, "#/definitions/")
			body = name
			if _, ok := spec.Definitions[name]; !ok || !strings.HasPrefix(name, "v1.") {
				t.Errorf("invalid request DTO for %s %s: %s", method, path, name)
			}
		}
		if path != "/api/v1/mcp" && slices.Contains(op.Consumes, "application/json") != (body != "") {
			t.Errorf("JSON content type and body disagree for %s %s", method, path)
		}
		if want := expectedBodies[route.Method+" "+path]; want != "" && body != want {
			t.Errorf("%s %s binds %s, Swagger has %s", method, path, want, body)
		}
	}
	for path, ops := range spec.Paths {
		for method := range ops {
			t.Errorf("stale operation: %s %s", method, path)
		}
	}
	for name, want := range map[string][]string{
		"v1.CommentRequest":         {"body", "nickname"},
		"v1.ModerateCommentRequest": {"reply", "status"},
		"v1.MCPTokenResponse":       {"Expires", "ID", "LastUsed", "Name", "Scopes"},
	} {
		got := slices.Sorted(maps.Keys(spec.Definitions[name].Properties))
		if !slices.Equal(got, want) {
			t.Errorf("%s fields %v, want %v", name, got, want)
		}
	}
}
