package agent

import (
	"context"
	"strings"
	"testing"

	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestToolScopes(t *testing.T) {
	for _, scope := range []string{"read", strings.Join(identity.MCPScopeNames, ",")} {
		a := access{t: identity.MCPToken{Scopes: scope}}
		ctx := context.Background()
		left, right := mcp.NewInMemoryTransports()
		session, e := a.server().Connect(ctx, left, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer session.Close()
		client, e := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, right, nil)
		if e != nil {
			t.Fatal(e)
		}
		defer client.Close()
		result, e := client.ListTools(ctx, nil)
		if e != nil {
			t.Fatal(e)
		}
		names := map[string]bool{}
		for _, tool := range result.Tools {
			names[tool.Name] = true
		}
		if !names["get_page"] || names["create_page"] != (scope != "read") || names["publish_page"] != (scope != "read") || names["update_site"] != (scope != "read") || !names["articles"] || names["publish"] != (scope != "read") || names["upload"] != (scope != "read") {
			t.Fatal(names)
		}
	}
}
