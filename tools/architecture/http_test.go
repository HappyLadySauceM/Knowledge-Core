package architecture

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/types/typeutil"
)

const (
	apiV1      = module + "cmd/app/types/api/v1"
	commonHTTP = module + "cmd/app/types/common"
	ginPath    = "github.com/gin-gonic/gin"
)

// inspectHTTP checks declarations and the actual values crossing the HTTP boundary.
// inspectHTTP 同时检查声明和实际跨越 HTTP 边界的值。
func inspectHTTP(path, layer string, file *ast.File, info *types.Info) []string {
	route := strings.HasPrefix(path, module+"cmd/app/routes/") || path == module+"cmd/app/middleware" || path == module+"cmd/app/router"
	business := layer == "domain" || layer == "application" || layer == "contracts"
	if !route && !business && path != apiV1 && path != commonHTTP {
		return nil
	}
	var failures []string
	fail := func(reason string) { failures = append(failures, reason) }
	var mcp, gin bool
	for _, imp := range file.Imports {
		target, _ := strconv.Unquote(imp.Path.Value)
		mcp = mcp || target == "github.com/modelcontextprotocol/go-sdk/mcp"
		gin = gin || target == ginPath
		if path == apiV1 && target != "time" {
			fail("HTTP DTO depends on external type: " + target)
		}
		if path == commonHTTP && (strings.HasPrefix(target, module+"internal/") || strings.HasPrefix(target, module+"cmd/")) {
			fail("HTTP envelope depends on business code: " + target)
		}
		if route && path != module+"cmd/app/router" && (target == module+"cmd/app/assembly" || target == module+"cmd/app/svc") {
			fail("handler imports dependency assembly: " + target)
		}
	}
	// MCP tool arguments are decoded by the SDK, independently of the REST API.
	// MCP 工具参数由 SDK 独立解析，与 REST API 分开。
	protocol := path == module+"cmd/app/routes/agent" && mcp && !gin
	named := map[*ast.StructType]bool{}
	ast.Inspect(file, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.TypeSpec:
			if path == apiV1 {
				if dto, ok := n.Type.(*ast.StructType); ok && !n.Assign.IsValid() {
					named[dto] = true
				} else {
					fail("HTTP DTO must declare an independent struct: " + n.Name.Name)
				}
			}
		case *ast.StructType:
			if path == apiV1 && !named[n] {
				fail("anonymous struct in HTTP DTO")
			}
		case *ast.Field:
			if n.Tag == nil {
				break
			}
			raw, _ := strconv.Unquote(n.Tag.Value)
			tag := reflect.StructTag(raw)
			if (business || path == apiV1) && tag.Get("gorm") != "" {
				fail("persistence tag outside adapter: " + raw)
			}
			binding := tag.Get("binding") != "" || tag.Get("form") != "" || tag.Get("uri") != "" || tag.Get("header") != ""
			if business && binding {
				fail("HTTP binding in business layer: " + raw)
			}
			if route && (binding || !protocol && tag.Get("json") != "") {
				fail("HTTP fields belong in types/api/v1: " + raw)
			}
		case *ast.InterfaceType:
			if path == apiV1 {
				fail("untyped HTTP payload")
			}
		case *ast.Ident:
			if path == apiV1 && info != nil && info.Uses[n] == types.Universe.Lookup("any") {
				fail("untyped HTTP payload")
			}
		case *ast.CallExpr:
			if !route || info == nil {
				break
			}
			fn := typeutil.Callee(info, n)
			if fn == nil || fn.Pkg() == nil {
				break
			}
			index, request := payloadIndex(fn.Pkg().Path(), fn.Name(), protocol)
			if index < 0 || index >= len(n.Args) {
				break
			}
			t := info.TypeOf(n.Args[index])
			if !httpPayload(t, request) {
				fail(fmt.Sprintf("%s uses non-v1 HTTP payload %v", fn.Name(), t))
			}
		}
		return true
	})
	return failures
}

// payloadIndex identifies body/query decoders and JSON writers by their resolved package.
// payloadIndex 按解析后的包路径定位请求绑定与响应序列化参数。
func payloadIndex(pkg, name string, protocol bool) (int, bool) {
	switch pkg {
	case commonHTTP:
		switch name {
		case "DecodeJSON", "DecodeBoundedJSON":
			return 1, true
		case "Success":
			return 1, false
		case "Response":
			return 3, false
		case "Result":
			return 2, false
		}
	case ginPath:
		switch name {
		case "JSON", "AsciiJSON", "IndentedJSON", "SecureJSON", "PureJSON", "JSONP", "AbortWithStatusJSON", "AbortWithStatusPureJSON":
			return 1, false
		}
		if strings.HasPrefix(name, "ShouldBind") || strings.HasPrefix(name, "MustBind") || strings.HasPrefix(name, "Bind") {
			return 0, true
		}
	case "encoding/json":
		if protocol {
			break
		}
		switch name {
		case "Unmarshal":
			return 1, true
		case "Decode":
			return 0, true
		case "Marshal", "MarshalIndent", "Encode":
			return 0, false
		}
	}
	return -1, false
}

func httpPayload(t types.Type, request bool) bool {
	if t == nil {
		return false
	}
	switch v := types.Unalias(t).(type) {
	case *types.Pointer:
		return httpPayload(v.Elem(), request)
	case *types.Slice:
		return httpPayload(v.Elem(), request)
	case *types.Array:
		return httpPayload(v.Elem(), request)
	case *types.Named:
		return v.Obj().Pkg() != nil && v.Obj().Pkg().Path() == apiV1
	case *types.Basic:
		return !request && (v.Kind() == types.UntypedNil || v.Info()&(types.IsBoolean|types.IsInteger|types.IsFloat|types.IsString) != 0)
	}
	return false
}

func TestHTTPPayloadBoundaries(t *testing.T) {
	fs := token.NewFileSet()
	stub, err := parser.ParseFile(fs, "common.go", `package common
 func DecodeJSON(c, in any){}
 func Success(c,v any){}
 func Result(c,fail,v,err any){}
 func Response(c,status,msg,v any){}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{}).Check(commonHTTP, fs, []*ast.File{stub}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`var x struct{Text string}; http.DecodeJSON(nil,&x)`,
		`type Local struct{}; var x Local; http.DecodeJSON(nil,&x)`,
		`type Local struct{}; http.Success(nil,[]Local{})`,
		`http.Result(nil,nil,map[string]any{"ok":true},nil)`,
		`var x any; http.Response(nil,200,"ok",x)`,
	} {
		src := `package routes;import http "` + commonHTTP + `";func handle(){` + body + `}`
		file, err := parser.ParseFile(fs, "fixture.go", src, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}
		path := module + "cmd/app/routes/example"
		if _, err = (&types.Config{Importer: fixtureImporter{pkg}}).Check(path, fs, []*ast.File{file}, info); err != nil {
			t.Fatal(err)
		}
		if len(inspect(path, file, info)) == 0 {
			t.Errorf("HTTP leakage accepted: %s", body)
		}
	}
}

func TestAdapterBoundaryFixtures(t *testing.T) {
	for _, tc := range []struct{ path, source string }{
		{"cmd/app/types/api/v1", `import model "` + module + `internal/content/application"; type Payload struct{ model.Term }`},
		{"cmd/app/types/api/v1", `type Response struct{ Rows []struct{ID string} }`},
		{"cmd/app/types/api/v1", `type Request = struct{ Name string }`},
		{"cmd/app/routes/content", `type Input struct{ Name string "json:\"name\"" }`},
		{"internal/example/application", `import "` + apiV1 + `"`},
		{"internal/example/application", `type Query struct{ Page int "form:\"page\"" }`},
		{"internal/example/contracts", `type View struct{ ID int "gorm:\"column:id\"" }`},
		{"internal/example/infrastructure", `type exampleRow application.View`},
		{"internal/example/application", `import "database/sql"`},
	} {
		f, err := parser.ParseFile(token.NewFileSet(), "fixture.go", "package fixture;"+tc.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(inspect(module+tc.path, f, nil)) == 0 {
			t.Errorf("adapter leakage accepted: %s", tc.source)
		}
	}
}
