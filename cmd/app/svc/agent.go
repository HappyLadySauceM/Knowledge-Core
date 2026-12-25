package svc

import (
	"context"
	"crypto/rand"
	"encoding/base64"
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

// Use a private file for single-instance deployments. Publish only a complete key,
// so concurrent starters never overwrite each other's keys or read partial bytes.
// 单实例部署使用私有文件。仅在密钥写完后创建目标链接，避免并发启动覆盖或读取半成品。
func localAIKey(path string) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		var f *os.File
		f, err = os.CreateTemp(dir, ".kc-ai-*")
		if err != nil {
			return "", err
		}
		defer os.Remove(f.Name())
		key := make([]byte, 32)
		rand.Read(key)
		_, err = f.WriteString(base64.StdEncoding.EncodeToString(key))
		if err == nil {
			err = f.Sync()
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return "", err
		}
		if err = os.Link(f.Name(), path); err != nil && !errors.Is(err, os.ErrExist) {
			return "", err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 44 {
		return "", errors.New("invalid AI key file or permissions")
	}
	b, err := os.ReadFile(path)
	return string(b), err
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
	provider := infra.NewProvider(secret, os.Getenv("KNOWLEDGE_CORE_AI_TRUSTED_BASE_URL"))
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
