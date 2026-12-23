// Package main starts the Knowledge-Core HTTP API.
// Package main 启动 Knowledge-Core HTTP API。
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app"
)

// @title       KnowledgeCore API
// @version     1.0
// @description KnowledgeCore versioned REST API.
// @description KnowledgeCore 版本化 REST API。
// @BasePath    /
// @schemes     http https
// @securityDefinitions.apikey SessionCookie
// @in header
// @name Cookie
// @description Send the host-only __Host-kc_session cookie.
// @securityDefinitions.apikey MCPBearer
// @in header
// @name Authorization
// @description Bearer token issued by the site owner.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := app.NewRootCommand().ExecuteContext(ctx); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
