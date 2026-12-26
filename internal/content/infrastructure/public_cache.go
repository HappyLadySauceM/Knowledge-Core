package infrastructure

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
)

type publicKey struct {
	kind, slug, category, tag string
	offset, limit             int
	directory                 bool
}

type publicCache struct {
	mu      sync.Mutex
	version int64
	entries map[publicKey][]byte
	size    int
}

// publicRead only reuses immutable public results from the current database generation.
// publicRead 只复用当前数据库公开版本对应的不可变结果。
func publicRead[T any](ctx context.Context, s *Store, key publicKey, load func() (T, error)) (T, error) {
	var version int64
	if err := s.db.WithContext(ctx).Raw("SELECT version FROM content_public_version WHERE id=1").Row().Scan(&version); err != nil {
		return load()
	}
	c := &s.public
	c.mu.Lock()
	if version > c.version || c.entries == nil {
		c.version = version
		c.entries = make(map[publicKey][]byte)
		c.size = 0
	}
	var hit []byte
	if version == c.version {
		hit = c.entries[key]
	}
	c.mu.Unlock()
	if hit != nil {
		var v T
		if json.Unmarshal(hit, &v) == nil {
			return v, nil
		}
	}
	v, err := load()
	if err != nil {
		return v, err
	}
	data, err := json.Marshal(v)
	if err != nil || len(data) > 1<<20 || len(data) <= 2 {
		return v, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	// A slower read must not repopulate a generation invalidated by another request.
	// 旧查询晚到时不能污染其他请求已经切换到的新版本。
	if version == c.version && c.entries[key] == nil && len(c.entries) < 128 && c.size+len(data) <= 8<<20 {
		c.entries[key] = data
		c.size += len(data)
	}
	return v, nil
}

func (s *Store) Browse(ctx context.Context, in application.ArticleQuery, featured bool, exclude string) ([]application.ArticleView, error) {
	load := func() ([]application.ArticleView, error) { return s.browse(ctx, in, featured, exclude) }
	if (!in.Compact && !in.Directory) || in.Search != "" || featured || exclude != "" || len(in.Category)+len(in.Tag) > 256 {
		return load()
	}
	return publicRead(ctx, s, publicKey{kind: "list", category: in.Category, tag: in.Tag, offset: in.Offset, limit: in.Limit, directory: in.Directory}, load)
}

func (s *Store) PublishedBySlug(ctx context.Context, slug string) (application.ArticleView, error) {
	return publicRead(ctx, s, publicKey{kind: "article", slug: slug}, func() (application.ArticleView, error) { return s.publishedBySlug(ctx, slug) })
}

func (s *Store) PublicPages(ctx context.Context, slug string) ([]application.PageView, error) {
	return publicRead(ctx, s, publicKey{kind: "page", slug: slug}, func() ([]application.PageView, error) { return s.publicPages(ctx, slug) })
}
