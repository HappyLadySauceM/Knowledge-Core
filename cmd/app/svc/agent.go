package svc

import (
	"context"
	"errors"
	"os"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
)

func (s *ServiceContext) configureAgent() {
	s.MCP = identity.MCPAccess{Auth: s.Identity, Store: idinfra.MCPStore{DB: s.DB}}
	s.AI = app.New(infra.Store{DB: s.DB}, infra.NewProvider(os.Getenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY"), os.Getenv("KNOWLEDGE_CORE_AI_TRUSTED_BASE_URL")), s.searchPublished)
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
