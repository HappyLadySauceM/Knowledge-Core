package architecture

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"go/types"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/tools/go/packages"
)

const module = "github.com/HappyLadySauceM/Knowledge-Core/"

var owners = map[string]string{
	"identity_settings": "identity", "identity_security_events": "identity", "notification_settings": "notification",
	"identity_mcp_state": "identity", "identity_mcp_tokens": "identity", "identity_mcp_logs": "identity", "agent_ai_settings": "agent", "agent_ai_limits": "agent", "agent_ai_usage": "agent", "agent_ai_calls": "agent",
	"content_public_version": "content", "content_pages": "content", "content_page_revisions": "content",
	"content_friend_links": "content", "content_terms": "content", "content_comments": "content",
	"knowledge_extraction_configuration": "knowledge", "knowledge_quiet_windows": "knowledge", "knowledge_extractions": "knowledge", "knowledge_extraction_cursors": "knowledge", "knowledge_feedback": "knowledge", "knowledge_catalog": "knowledge", "knowledge_domains": "knowledge", "knowledge_aliases": "knowledge", "knowledge_entries": "knowledge", "knowledge_versions": "knowledge", "knowledge_skills": "knowledge", "knowledge_skill_versions": "knowledge", "knowledge_candidates": "knowledge", "knowledge_sources": "knowledge", "knowledge_provenance": "knowledge",
	"users": "identity", "password_credentials": "identity", "external_identities": "identity", "sessions": "identity", "action_tokens": "identity",
	"organizations": "organization", "memberships": "organization", "departments": "organization", "membership_departments": "organization", "organization_invitations": "organization", "organization_topologies": "organization",
	"email_outbox": "notification", "audit_events": "audit",
	"content_provenance": "content", "content_articles": "content", "content_revisions": "content", "content_proposals": "content", "content_site": "content",
	"collaboration_group_references": "collaboration", "collaboration_reply_links": "collaboration", "collaboration_access": "collaboration", "collaboration_groups": "collaboration", "collaboration_participants": "collaboration", "collaboration_messages": "collaboration", "collaboration_read_cursors": "collaboration", "execution_artifacts": "execution", "execution_imports": "execution", "execution_queue": "execution", "execution_tasks": "execution", "execution_runs": "execution", "execution_operations": "execution", "execution_checkpoints": "execution", "execution_schedules": "execution", "execution_triggers": "execution",
	"agent_connections": "agent", "agent_connection_versions": "agent", "agent_configurations": "agent", "agent_configuration_versions": "agent",
	"media_provenance": "media", "media_assets": "media", "media_pools": "media", "media_uploads": "media", "media_objects": "media", "media_references": "media",
}
var sqlTables = regexp.MustCompile(`(?i)\b(?:from|join|update|into|references|truncate(?:\s+table)?|alter\s+table)\s+(?:(?:[a-z_][a-z0-9_]*|"[a-z_][a-z0-9_]*")\.)?("?[a-z_][a-z0-9_]*"?)`)
var sqlComments = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\r\n]*`)
var sqlCTEs = regexp.MustCompile(`(?i)(?:\bwith(?:\s+recursive)?|,)\s+("?[a-z_][a-z0-9_]*"?)\s+as\s*\(`)
var snapshotTypes = map[string]bool{"ExtractionConfigurationState": true, "QuietWindowState": true, "ExtractionState": true, "FeedbackState": true, "DomainState": true, "SourceState": true, "ContentState": true, "FragmentState": true, "EntryState": true, "VersionState": true, "BaseState": true, "AppliedState": true, "CandidateState": true, "AutomaticChecks": true, "KnowledgePinState": true, "SkillState": true, "GroupState": true, "MessageState": true, "Participant": true, "ReferenceState": true, "TaskState": true, "DelegationState": true, "RunState": true, "ScheduleState": true, "TimingState": true, "ConnectionState": true, "AgentState": true, "AssetState": true, "PageState": true, "PageRevisionState": true, "ArticleState": true, "AccountState": true, "SessionState": true, "TokenState": true, "OrganizationState": true, "MembershipState": true, "DepartmentState": true, "InvitationState": true, "DeliverySnapshot": true, "Event": true, "EmailCommand": true}
var adapterTags = regexp.MustCompile(`(?:gorm|json|binding):`)
var assemblyPackages = map[string]bool{module + "cmd/app/svc": true, module + "cmd/app/assembly": true}

const transactionAssembly = module + "cmd/app/assembly"

func location(path string) (string, string) {
	if path == module+"pkg/audit" {
		return "audit", "infrastructure"
	}
	rel, ok := strings.CutPrefix(path, module+"internal/")
	if !ok {
		return "", ""
	}
	p := strings.Split(rel, "/")
	if len(p) > 1 {
		return p[0], p[1]
	}
	return "", ""
}

// inspect enforces source boundaries; transaction/concurrency properties require database tests.
// inspect 检查源码边界；事务与并发性质仍需数据库测试。
func inspect(path string, f *ast.File, info *types.Info) []string {
	ctx, layer := location(path)
	failures := inspectHTTP(path, layer, f, info)
	fail := func(reason string) { failures = append(failures, reason) }
	for _, imp := range f.Imports {
		target, _ := strconv.Unquote(imp.Path.Value)
		if !strings.HasPrefix(path, module+"tools/") && strings.HasPrefix(target, module+"tools/") {
			fail("runtime imports development tool: " + target)
		}
		other, otherLayer := location(target)
		if strings.HasPrefix(path, module+"pkg/") && (strings.HasPrefix(target, module+"internal/") || strings.HasPrefix(target, module+"cmd/")) {
			fail("public technical package imports application code: " + target)
		}
		if path == transactionAssembly && otherLayer == "domain" {
			fail("transaction assembly imports business model: " + target)
		}
		if ctx == "" && other != "" && (otherLayer == "domain" || otherLayer == "infrastructure") && !assemblyPackages[path] {
			fail("unapproved internal adapter access: " + target)
		}
		if ctx != "" && strings.HasPrefix(target, module+"cmd/") {
			fail("business module imports executable layer: " + target)
		}
		if ctx != "" && other != "" && other != ctx && otherLayer != "contracts" {
			fail("cross-context internal import: " + target)
		}
		if layer == "domain" && strings.Contains(strings.Split(target, "/")[0], ".") {
			fail("domain external dependency: " + target)
		}
		if layer == "contracts" && strings.Contains(strings.Split(target, "/")[0], ".") {
			fail("contract external dependency: " + target)
		}
		if layer == "application" && (target == "database/sql" || target == "net/http" || strings.HasPrefix(target, "go.opentelemetry.io/") || target == module+"pkg/observability" || otherLayer == "infrastructure" || target == "gorm.io/gorm" || strings.Contains(target, "gin-gonic") || strings.Contains(target, "go-redis")) {
			fail("application infrastructure dependency: " + target)
		}
		if strings.HasPrefix(path, module+"cmd/app/routes/") || path == module+"cmd/app/middleware" {
			redisRateAdapter := path == module+"cmd/app/middleware"
			if target == "gorm.io/gorm" || (strings.Contains(target, "go-redis") && !redisRateAdapter) || target == "database/sql" {
				fail("HTTP persistence dependency: " + target)
			}
			if other != "" && otherLayer != "application" && otherLayer != "contracts" {
				fail("HTTP internal dependency: " + target)
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.TypeSpec:
			if layer == "infrastructure" && strings.HasSuffix(v.Name.Name, "Row") {
				if _, ok := v.Type.(*ast.StructType); !ok || v.Assign.IsValid() {
					fail("persistence row must define its own fields: " + v.Name.Name)
				}
			}
			if layer == "domain" {
				if s, ok := v.Type.(*ast.StructType); ok {
					detached := snapshotTypes[v.Name.Name]
					for _, field := range s.Fields.List {
						if field.Tag != nil && adapterTags.MatchString(field.Tag.Value) {
							fail("domain adapter tag: " + v.Name.Name)
						}
						if len(field.Names) == 0 && !detached {
							if id, ok := field.Type.(*ast.Ident); ok && id.IsExported() {
								fail("mutable embedded domain state: " + v.Name.Name)
							}
						}
						for _, name := range field.Names {
							if name.IsExported() && !detached {
								fail("mutable domain state: " + v.Name.Name + "." + name.Name)
							}
						}
					}
				}
			}
			if layer == "application" && v.Assign.IsValid() && info != nil {
				if exposesDomain(info.TypeOf(v.Type), map[types.Type]bool{}) {
					fail("application domain alias: " + v.Name.Name)
				}
			}
			if layer == "contracts" && info != nil && exposesDomain(info.TypeOf(v.Type), map[types.Type]bool{}) {
				fail("contract leaks domain type: " + v.Name.Name)
			}
		case *ast.FuncDecl:
			if info != nil && layer == "application" && v.Name.IsExported() && v.Recv != nil {
				signature := info.TypeOf(v.Type)
				if obj := info.Defs[v.Name]; obj != nil {
					signature = obj.Type()
				}
				if strings.Contains(types.TypeString(info.TypeOf(v.Recv.List[0].Type), nil), ".Service") && exposesDomain(signature, map[types.Type]bool{}) {
					fail("use case leaks domain type: " + v.Name.Name)
				}
			}
			if v.Name.Name == "TableName" && v.Body != nil && ctx != "" {
				table := ""
				if len(v.Body.List) == 1 {
					if ret, ok := v.Body.List[0].(*ast.ReturnStmt); ok && len(ret.Results) == 1 {
						if info != nil {
							if value := info.Types[ret.Results[0]].Value; value != nil && value.Kind() == constant.String {
								table = constant.StringVal(value)
							}
						} else if literal, ok := ret.Results[0].(*ast.BasicLit); ok && literal.Kind == token.STRING {
							table, _ = strconv.Unquote(literal.Value)
						}
					}
				}
				if owner, ok := owners[table]; !ok || owner != ctx {
					fail("dynamic, foreign or unknown model table: " + table)
				}
			}
		case *ast.SelectorExpr:
			if (ctx != "" || path == transactionAssembly || strings.HasPrefix(path, module+"pkg/")) && info != nil && v.Sel.Name == "ConnPool" {
				if obj := info.Uses[v.Sel]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "gorm.io/gorm" {
					fail("direct GORM connection access: ConnPool")
				}
			}
		case *ast.CallExpr:
			if info == nil {
				break
			}
			sel, ok := v.Fun.(*ast.SelectorExpr)
			if !ok {
				break
			}
			name := sel.Sel.Name
			obj := info.Uses[sel.Sel]
			if obj != nil && obj.Pkg() != nil && strings.HasPrefix(path, module+"pkg/") && (obj.Pkg().Path() == "database/sql" || strings.HasPrefix(obj.Pkg().Path(), "github.com/jackc/pgx")) {
				switch name {
				case "Exec", "ExecContext", "Query", "QueryContext", "QueryRow", "QueryRowContext", "Prepare", "PrepareContext", "CopyFrom", "SendBatch":
					fail("technical adapter bypasses checked GORM storage: " + name)
				}
			}
			if obj == nil || obj.Pkg() == nil || obj.Pkg().Path() != "gorm.io/gorm" {
				break
			}
			if ctx == "" && path != transactionAssembly {
				if strings.HasPrefix(path, module+"pkg/") {
					// Check DB operations, not callback registration methods with matching names.
					// 检查 DB 操作，不将名称相同的回调注册方法当作数据访问。
					signature, ok := obj.Type().(*types.Signature)
					if ok && signature.Recv() != nil {
						receiver := signature.Recv().Type()
						if pointer, ok := receiver.(*types.Pointer); ok {
							receiver = pointer.Elem()
						}
						if named, ok := receiver.(*types.Named); ok && named.Obj().Name() == "DB" {
							switch name {
							case "Raw", "Exec", "Table", "Model", "Where", "Or", "Not", "Joins", "Select", "Having", "Order", "Group", "Create", "Save", "Delete", "Find", "First", "Take", "Last", "Scan", "Updates", "Update", "UpdateColumn", "UpdateColumns", "Pluck", "Count", "Migrator", "AutoMigrate", "Connection":
								fail("unregistered technical persistence adapter: " + name)
							case "DB":
								if path != module+"pkg/observability" {
									fail("unapproved technical connection access")
								}
							}
						}
					}
				}
				break
			}
			if path == transactionAssembly {
				if name != "WithContext" && name != "Transaction" {
					fail("transaction assembly performs persistence operation: " + name)
				}
				break
			}
			switch name {
			case "Migrator", "AutoMigrate", "DB", "Connection":
				fail("business adapter persistence escape: " + name)
				break
			}
			if len(v.Args) == 0 {
				break
			}
			if name == "Model" || name == "Create" || name == "Save" {
				model := info.TypeOf(v.Args[0])
				for {
					switch value := model.(type) {
					case *types.Pointer:
						model = value.Elem()
					case *types.Slice:
						model = value.Elem()
					default:
						goto modelResolved
					}
				}
			modelResolved:
				named, ok := model.(*types.Named)
				if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg().Path() != path {
					fail("dynamic or foreign GORM model")
				} else if method, _, _ := types.LookupFieldOrMethod(model, true, nil, "TableName"); method == nil {
					fail("GORM model without explicit table ownership")
				}
				break
			}
			if name != "Table" && name != "Raw" && name != "Exec" && name != "Joins" && name != "Where" && name != "Not" && name != "Or" && name != "Select" && name != "Having" && name != "Order" && name != "Group" {
				break
			}
			value := info.Types[v.Args[0]].Value
			if value == nil || value.Kind() != constant.String {
				fail("dynamic SQL/table expression: " + name)
				break
			}
			s := sqlComments.ReplaceAllString(constant.StringVal(value), " ")
			ctes := map[string]bool{}
			for _, cte := range sqlCTEs.FindAllStringSubmatch(s, -1) {
				ctes[strings.ToLower(strings.Trim(cte[1], `"`))] = true
			}
			refs := sqlTables.FindAllStringSubmatch(s, -1)
			indices := sqlTables.FindAllStringSubmatchIndex(s, -1)
			filtered := refs[:0]
			for i, ref := range refs {
				if sqlValueFrom(s, indices[i][0]) {
					continue
				}
				filtered = append(filtered, ref)
			}
			refs = filtered
			if name == "Table" {
				parts := strings.Fields(s)
				if len(parts) > 0 {
					refs = append(refs, []string{"", parts[0]})
				}
			}
			for _, ref := range refs {
				table := strings.ToLower(strings.Trim(ref[1], `"`))
				if name == "Table" {
					parts := strings.Split(table, ".")
					table = strings.Trim(parts[len(parts)-1], `"`)
					if _, ok := owners[table]; !ok {
						fail("unknown table: " + table)
					}
				}
				if owner, ok := owners[table]; ok && owner != ctx {
					fail("foreign table: " + table)
				}
				if _, ok := owners[table]; !ok && !ctes[table] {
					fail("unregistered SQL table: " + table)
				}
			}
		}
		return true
	})
	return failures
}

// sqlValueFrom distinguishes FROM in SQL value expressions from a relation reference.
// sqlValueFrom 区分 SQL 值表达式中的 FROM 与关系引用。
func sqlValueFrom(sql string, at int) bool {
	var stack []string
	word := ""
	for i := 0; i < at; i++ {
		c := sql[i]
		if c == '\'' || c == '"' {
			quote := c
			i++
			for i < at {
				if sql[i] == quote {
					if i+1 < at && sql[i+1] == quote {
						i += 2
						continue
					}
					break
				}
				i++
			}
			word = ""
			continue
		}
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_' {
			word += string(c)
			continue
		}
		if c == '(' {
			stack = append(stack, strings.ToLower(word))
			word = ""
			continue
		}
		if c == ')' {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			word = ""
			continue
		}
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			word = ""
		} else if i+1 < at && sql[i+1] != '(' {
			word = ""
		}
	}
	if len(stack) == 0 || !strings.HasPrefix(strings.ToLower(sql[at:]), "from") {
		return false
	}
	switch stack[len(stack)-1] {
	case "extract", "trim", "substring":
		return true
	}
	return false
}

type fixtureImporter struct{ pkg *types.Package }

func (i fixtureImporter) Import(path string) (*types.Package, error) {
	if path == i.pkg.Path() {
		return i.pkg, nil
	}
	return nil, fmt.Errorf("unexpected fixture import %s", path)
}

func TestDomainLeakageFixtures(t *testing.T) {
	pkg := types.NewPackage(module+"internal/organization/domain", "domain")
	obj := types.NewTypeName(token.NoPos, pkg, "Membership", nil)
	named := types.NewNamed(obj, types.NewStruct(nil, nil), nil)
	_ = named
	pkg.Scope().Insert(obj)
	pkg.MarkComplete()
	for _, body := range []string{`type Result = domain.Membership`, `type Service struct{};func(*Service)Read()domain.Membership{return domain.Membership{}}`, `type Result struct{ Value []domain.Membership };type Service struct{};func(*Service)Read()Result{return Result{}}`} {
		fs := token.NewFileSet()
		f, e := parser.ParseFile(fs, "fixture.go", `package application;import "`+pkg.Path()+`";`+body, 0)
		if e != nil {
			t.Fatal(e)
		}
		info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue), Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
		if _, e := (&types.Config{Importer: fixtureImporter{pkg}}).Check(module+"internal/organization/application", fs, []*ast.File{f}, info); e != nil {
			t.Fatal(e)
		}
		if len(inspect(module+"internal/organization/application", f, info)) == 0 {
			t.Fatal("domain type leaked through use case", body)
		}
	}
}

// TestSQLViolationFixtures checks SQL strings using type information, including dynamic expressions.
// TestSQLViolationFixtures 使用类型信息检查 SQL 字符串，包括动态表达式。
func TestSQLViolationFixtures(t *testing.T) {
	fs := token.NewFileSet()
	gormFile, err := parser.ParseFile(fs, "gorm.go", `package gorm; type DB struct{ConnPool any};func(*DB)Raw(string){};func(*DB)Where(any){};func(*DB)Table(string){};func(*DB)Model(any){};func(*DB)Migrator(){};func(*DB)DB(){};func(*DB)Or(any){}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	gormPkg, err := (&types.Config{}).Check("gorm.io/gorm", fs, []*ast.File{gormFile}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{`db.Raw("SELECT * FROM users")`, `db.Raw("SELECT * FROM public.users")`, `db.Raw("SELECT * FROM \"public\".\"users\"")`, `db.Where("EXISTS(SELECT 1 FROM users)")`, `db.Table("users")`, `db.Table(name)`, `db.Raw("SELECT * FROM "+name)`, `db.Raw("SELECT * FROM /* comment */ users")`, `db.Raw("SELECT * FROM unregistered_records")`, `var q any = "EXISTS(SELECT 1 FROM users)";db.Where(q)`, `db.Or(opaque)`, `db.Model(opaque)`, `db.Model(&unmapped{})`, `db.Migrator()`, `db.DB()`, `_ = db.ConnPool`} {
		t.Run(query, func(t *testing.T) {
			source := `package infrastructure; import "gorm.io/gorm";type unmapped struct{};func bad(db *gorm.DB,name string,opaque any){` + query + `}`
			fs := token.NewFileSet()
			f, e := parser.ParseFile(fs, "fixture.go", source, 0)
			if e != nil {
				t.Fatal(e)
			}
			info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue), Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
			if _, e := (&types.Config{Importer: fixtureImporter{gormPkg}}).Check(module+"internal/organization/infrastructure", fs, []*ast.File{f}, info); e != nil {
				t.Fatal(e)
			}
			if len(inspect(module+"internal/organization/infrastructure", f, info)) == 0 {
				t.Fatal("SQL violation accepted")
			}
			for _, path := range []string{module + "pkg/audit", module + "pkg/rogue"} {
				if len(inspect(path, f, info)) == 0 {
					t.Fatal("technical SQL violation accepted", path)
				}
			}
			if len(inspect(transactionAssembly, f, info)) == 0 {
				t.Fatal("transaction assembly persistence operation accepted")
			}
		})
	}
	for _, body := range []string{
		`type row struct{};func(row)TableName()string{return "memberships"};func good(db *gorm.DB){db.Model(&row{});db.Where("organization_id=?")}`,
		`type unrelated struct{};func(unrelated)Where(any){};func good(db unrelated,q any){db.Where(q)}`,
	} {
		fs := token.NewFileSet()
		f, err := parser.ParseFile(fs, "valid.go", `package infrastructure;import "gorm.io/gorm";var _ *gorm.DB;`+body, 0)
		if err != nil {
			t.Fatal(err)
		}
		info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue), Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
		if _, err := (&types.Config{Importer: fixtureImporter{gormPkg}}).Check(module+"internal/organization/infrastructure", fs, []*ast.File{f}, info); err != nil {
			t.Fatal(err)
		}
		if failures := inspect(module+"internal/organization/infrastructure", f, info); len(failures) != 0 {
			t.Fatal("valid adapter rejected", failures)
		}
	}
}

func exposesDomain(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	switch v := t.(type) {
	case *types.Named:
		if p := v.Obj().Pkg(); p != nil {
			_, l := location(p.Path())
			if l == "domain" {
				return true
			}
		}
		return exposesDomain(v.Underlying(), seen)
	case *types.Alias:
		return exposesDomain(types.Unalias(v), seen)
	case *types.Pointer:
		return exposesDomain(v.Elem(), seen)
	case *types.Slice:
		return exposesDomain(v.Elem(), seen)
	case *types.Array:
		return exposesDomain(v.Elem(), seen)
	case *types.Map:
		return exposesDomain(v.Key(), seen) || exposesDomain(v.Elem(), seen)
	case *types.Struct:
		for i := 0; i < v.NumFields(); i++ {
			if exposesDomain(v.Field(i).Type(), seen) {
				return true
			}
		}
	case *types.Signature:
		return exposesDomain(v.Params(), seen) || exposesDomain(v.Results(), seen)
	case *types.Tuple:
		for i := 0; i < v.Len(); i++ {
			if exposesDomain(v.At(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

func TestRepositoryBoundaries(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	pkgs, err := packages.Load(&packages.Config{Dir: root, Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo | packages.NeedImports | packages.NeedDeps}, "./...")
	if err != nil {
		t.Fatal(err)
	}
	if len(pkgs) == 0 {
		t.Fatal("no packages inspected")
	}
	for _, p := range pkgs {
		for _, e := range p.Errors {
			t.Error(e)
		}
		for _, f := range p.Syntax {
			for _, e := range inspect(p.PkgPath, f, p.TypesInfo) {
				t.Errorf("%s: %s", p.Fset.Position(f.Pos()).Filename, e)
			}
		}
	}
}

// TestInvalidFixtures proves checks reject isolated violations without changing production rules.
// TestInvalidFixtures 证明检查会拒绝隔离违规样例，无需改变生产规则。
func TestInvalidFixtures(t *testing.T) {
	fixtures := []struct{ layer, source string }{
		{"domain", `package domain; import "github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"`},
		{"application", `package application; import "go.opentelemetry.io/otel/trace"`},
		{"domain", `package domain; import "gorm.io/gorm"; type Account struct { ID string ` + "`json:\"id\"`" + `; DB *gorm.DB }`},
		{"application", `package application; import other "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"; var _ = other.NewStore`},
		{"contracts", `package contracts; import "gorm.io/gorm"; type Request struct { DB *gorm.DB }`},
		{"infrastructure", `package infrastructure; type row struct{}; func(row)TableName()string{return "users"}`},
		{"infrastructure", `package infrastructure; type row struct{};var table string;func(row)TableName()string{return table}`},
		{"application", `package application; import "github.com/HappyLadySauceM/Knowledge-Core/tools/architecture"`},
	}
	for i, v := range fixtures {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f, e := parser.ParseFile(token.NewFileSet(), "fixture.go", v.source, 0)
			if e != nil {
				t.Fatal(e)
			}
			if len(inspect(module+"internal/organization/"+v.layer, f, nil)) == 0 {
				t.Fatal("violation accepted")
			}
		})
	}
}

// TestTransactionAssemblyRejectsDomainImports keeps business decisions inside their owning contexts.
// TestTransactionAssemblyRejectsDomainImports 确保业务决策留在其所属上下文。
func TestTransactionAssemblyRejectsDomainImports(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "fixture.go", `package assembly;import "`+module+`internal/identity/domain"`, 0)
	if err != nil {
		t.Fatal(err)
	}
	if failures := inspect(transactionAssembly, f, nil); len(failures) == 0 {
		t.Fatal("assembly domain import accepted")
	}
}

// TestTechnicalPackageFixtures rejects reverse business dependencies.
// TestTechnicalPackageFixtures 拒绝技术包反向依赖业务。
func TestTechnicalPackageFixtures(t *testing.T) {
	for _, target := range []string{"internal/notification/application", "internal/identity/contracts", "cmd/app/assembly"} {
		f, e := parser.ParseFile(token.NewFileSet(), "fixture.go", `package observability;import "`+module+target+`"`, 0)
		if e != nil {
			t.Fatal(e)
		}
		if len(inspect(module+"pkg/observability", f, nil)) == 0 {
			t.Fatal("reverse dependency accepted", target)
		}
	}
}

func TestAuditTableOwnership(t *testing.T) {
	for _, table := range []string{"audit_events", "users", "memberships", "email_outbox"} {
		source := `package audit;type row struct{};func(row)TableName()string{return "` + table + `"}`
		file, err := parser.ParseFile(token.NewFileSet(), "audit.go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		failures := inspect(module+"pkg/audit", file, nil)
		if (len(failures) == 0) != (table == "audit_events") {
			t.Fatalf("audit table %s: %v", table, failures)
		}
	}
}

func TestTechnicalSQLDriverBypass(t *testing.T) {
	fs := token.NewFileSet()
	driver, err := parser.ParseFile(fs, "sql.go", `package sql;type DB struct{};func(*DB)Exec(string){}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{}).Check("database/sql", fs, []*ast.File{driver}, nil)
	if err != nil {
		t.Fatal(err)
	}
	source := `package rogue;import "database/sql";func bad(db *sql.DB){db.Exec("DELETE FROM users")}`
	file, err := parser.ParseFile(fs, "rogue.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue), Defs: make(map[*ast.Ident]types.Object), Uses: make(map[*ast.Ident]types.Object)}
	if _, err := (&types.Config{Importer: fixtureImporter{pkg}}).Check(module+"pkg/rogue", fs, []*ast.File{file}, info); err != nil {
		t.Fatal(err)
	}
	if len(inspect(module+"pkg/rogue", file, info)) == 0 {
		t.Fatal("SQL driver bypass accepted")
	}
}
