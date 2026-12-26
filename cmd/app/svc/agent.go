package svc

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
)

func localAIKey(path string) (string, error) {
	return localKey(path, ".kc-ai-*", nil)
}

func (s *ServiceContext) configureAgent(db config.DatabaseConfig) {
	s.MCP = identity.MCPAccess{Auth: s.Identity, Store: idinfra.MCPStore{DB: s.DB}}
	secret := os.Getenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY")
	if secret == "" {
		path := filepath.Join("data", "knowledge-core.ai-key")
		if db.Driver == "sqlite" {
			path = db.Path + ".ai-key"
		}
		var err error
		secret, err = localAIKey(path)
		if err != nil {
			slog.Warn("AI key file unavailable", "error", err)
		}
	}
	provider := infra.NewProvider(secret)
	s.AI = app.New(infra.Store{DB: s.DB}, provider, s.searchPublished)
}

func (s *ServiceContext) searchPublished(ctx context.Context, word, slug string) ([]app.Document, error) {
	var rows []content.ArticleView
	var err error
	if slug != "" {
		var a content.ArticleView
		a, err = s.Content.PublishedBySlug(ctx, slug)
		if errors.Is(err, content.ErrNotFound) {
			return nil, nil
		}
		rows = []content.ArticleView{a}
	} else {
		rows, err = s.Content.Published(ctx, word, 0, 8)
	}
	if err != nil {
		return nil, err
	}
	docs := []app.Document{}
	for _, r := range rows {
		docs = append(docs, app.Document{Source: app.Source{Title: r.Title, Slug: r.Slug}, Body: r.Summary + "\n" + r.Body})
	}
	return docs, nil
}
