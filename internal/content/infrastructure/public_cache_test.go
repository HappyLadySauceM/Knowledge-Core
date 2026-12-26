package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
)

func TestPublicCacheAcrossStores(t *testing.T) {
	ctx := context.Background()
	db, pool, err := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "public.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = sqlite.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	slug := "sample"
	now := time.Now()
	a := articleRow{ID: "a", OrganizationID: "o", OwnerID: "u", Title: "Sample", Slug: slug, Tags: "[]", Visibility: "private", Revision: 1, PublishedRevision: 1, PublicSlug: &slug, Version: 1, PublishedAt: &now}
	if err = db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	one, two := NewStore(db), NewStore(db)
	a.Body = strings.Repeat("中文", 80)
	if err = one.revision(ctx, a); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{one, two} {
		for directory, want := range map[bool]int{true: 0, false: 100} {
			rows, err := s.Browse(ctx, application.ArticleQuery{Compact: true, Directory: directory, Limit: 8}, false, "")
			if err != nil || len(rows) != 1 || rows[0].BodyLength != 160 || len([]rune(rows[0].Body)) != want {
				t.Fatalf("directory=%v rows=%v err=%v", directory, rows, err)
			}
		}
		if _, err := s.PublishedBySlug(ctx, slug); err != nil {
			t.Fatal(err)
		}
	}
	tx := db.Begin()
	if err := tx.Exec("UPDATE content_articles SET published_revision=0, public_slug=NULL").Error; err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatal(err)
	}
	if _, err := one.PublishedBySlug(ctx, slug); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("UPDATE content_articles SET published_revision=0, public_slug=NULL").Error; err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Store{one, two} {
		if _, err := s.PublishedBySlug(ctx, slug); !errors.Is(err, application.ErrNotFound) {
			t.Fatalf("withdrawn article: %v", err)
		}
		rows, err := s.Browse(ctx, application.ArticleQuery{Compact: true, Limit: 8}, false, "")
		if err != nil || len(rows) != 0 {
			t.Fatalf("withdrawn list: %v %v", rows, err)
		}
	}
}

func TestLateReadCannotReplaceNewPublicVersion(t *testing.T) {
	ctx := context.Background()
	db, pool, err := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "late.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = sqlite.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := NewStore(db)
	key := publicKey{kind: "page", slug: "news"}
	started, release, finished := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(finished)
		_, _ = publicRead(ctx, store, key, func() (string, error) {
			close(started)
			<-release
			return "old", nil
		})
	}()
	<-started
	defer func() {
		if release != nil {
			close(release)
			<-finished
		}
	}()
	if err := db.Exec("INSERT INTO content_pages(id,organization_id,slug,public_slug,version,revision,published_revision,updated_at) VALUES('one','org','news','news',1,1,1,CURRENT_TIMESTAMP)").Error; err != nil {
		t.Fatal(err)
	}
	calls := 0
	load := func() (string, error) { calls++; return "new", nil }
	check := func() {
		t.Helper()
		value, err := publicRead(ctx, store, key, load)
		if err != nil || value != "new" || calls != 1 {
			t.Fatalf("read %q calls=%d error=%v", value, calls, err)
		}
	}
	check()
	close(release)
	<-finished
	release = nil
	check()
}

func TestDirectoryAndCardsAcrossBatchBoundaries(t *testing.T) {
	ctx := context.Background()
	db, pool, err := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "catalog.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err = sqlite.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := NewStore(db)
	now := time.Now()
	total := 0
	for _, count := range []int{0, 8, 100, 101, 1001} {
		var articles []articleRow
		var revisions []revisionRow
		for ; total < count; total++ {
			id := fmt.Sprintf("p%04d", total)
			articles = append(articles, articleRow{ID: id, OrganizationID: "o", OwnerID: "u", Title: id, Slug: id, Tags: "[]", Visibility: "private", Revision: 1, PublishedRevision: 1, PublicSlug: &id, Version: 1, PublishedAt: &now})
			revisions = append(revisions, revisionRow{ArticleID: id, OrganizationID: "o", OwnerID: "u", Title: id, Slug: id, Tags: "[]", Visibility: "private", Revision: 1, Body: "正文", Summary: "摘要"})
		}
		if len(articles) > 0 {
			if err := db.CreateInBatches(articles, 25).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.CreateInBatches(revisions, 25).Error; err != nil {
				t.Fatal(err)
			}
		}
		for offset := 0; offset <= count; offset += 1000 {
			rows, err := s.Browse(ctx, application.ArticleQuery{Directory: true, Limit: 1000, Offset: offset}, false, "")
			if err != nil || len(rows) != min(count-offset, 1000) {
				t.Fatalf("directory %d/%d: got %d, %v", offset, count, len(rows), err)
			}
			for i, row := range rows {
				if row.Body != "" || row.Summary != "" || row.ID != fmt.Sprintf("p%04d", offset+i) {
					t.Fatal("unexpected directory projection or order", row)
				}
			}
		}
		cards, err := s.Browse(ctx, application.ArticleQuery{Compact: true, Limit: 8}, false, "")
		if err != nil || len(cards) != min(count, 8) || len(cards) > 0 && cards[0].Summary != "摘要" {
			t.Fatalf("cards %d: got %d, %v", count, len(cards), err)
		}
	}
	if err := db.Exec("INSERT INTO content_provenance(organization_id,article_id,slot,group_id) VALUES('o','p0000','revision:1','group')").Error; err != nil {
		t.Fatal(err)
	}
	cards, err := s.Browse(ctx, application.ArticleQuery{Compact: true, Limit: 8}, false, "")
	if err != nil || len(cards) != 8 || cards[0].ID != "p0001" {
		t.Fatalf("restricted source visible: %v %v", cards, err)
	}
}
