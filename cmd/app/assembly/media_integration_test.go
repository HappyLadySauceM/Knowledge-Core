package assembly_test

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediainfra "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

type mediaAuditFailure struct{}

func (mediaAuditFailure) Record(context.Context, string, string, string, string) error {
	return errors.New("injected media audit failure")
}

type brokenMediaWork struct{ media.UnitOfWork }

func (w brokenMediaWork) Within(ctx context.Context, fn func(media.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx media.Transaction) error { tx.Audit = mediaAuditFailure{}; return fn(tx) })
}
func mediaBytes(t *testing.T, kind string) media.BlobStore {
	t.Helper()
	if kind == "local" {
		s, e := mediainfra.NewLocalBytes(t.TempDir())
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	endpoint := os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("KNOWLEDGE_CORE_MEDIA_TEST_S3_ENDPOINT not configured")
	}
	ctx := context.Background()
	access, secret := os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_ACCESS_KEY"), os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_SECRET_KEY")
	client, e := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Secure: false, Region: "us-east-1"})
	if e != nil {
		t.Fatal(e)
	}
	bucket := "kc-test-" + schemaID(t)
	if e = client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		for object := range client.ListObjects(ctx, bucket, minio.ListObjectsOptions{Recursive: true}) {
			_ = client.RemoveObject(ctx, bucket, object.Key, minio.RemoveObjectOptions{})
		}
		_ = client.RemoveBucket(ctx, bucket)
	})
	s, e := mediainfra.NewS3Bytes(ctx, mediainfra.S3Options{Endpoint: endpoint, Bucket: bucket, Region: "us-east-1", AccessKey: access, SecretKey: secret})
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}
func TestMediaReferencesCASRollbackAndBytes(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		for _, storage := range []string{"local", "s3"} {
			t.Run(backend+"/"+storage, func(t *testing.T) {
				f := organizationFixture(t, backend)
				org, owner := organizationOwner(t, f)
				blobs := mediaBytes(t, storage)
				work := assembly.NewMediaWork(f.db, nil)
				service, e := media.New(work, blobs, media.Limits{MaxFileBytes: 200, QuotaBytes: 1000, UploadTimeout: time.Minute})
				if e != nil {
					t.Fatal(e)
				}
				upload := func(body string) media.AssetView {
					t.Helper()
					u, e := service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "note.md", Size: int64(len(body)), TextEdit: true})
					if e != nil {
						t.Fatal(e)
					}
					a, e := service.UploadBytes(f.ctx, owner, org, u.ID, strings.NewReader(body))
					if e != nil {
						t.Fatal(e)
					}
					return a
				}
				a := upload("old")
				if _, _, e = service.Open(f.ctx, "", "", a.ID, true); !errors.Is(e, media.ErrNotFound) {
					t.Fatal("private public access", e)
				}
				articles := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
				article, e := articles.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "With file", Slug: "with-file", Body: "[note](asset:" + a.ID + ")", Visibility: "organization"})
				if e != nil {
					t.Fatal(e)
				}
				if e = service.Delete(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedGeneration: 1}); !errors.Is(e, media.ErrReferenced) {
					t.Fatal("deleted referenced bytes", e)
				}
				if e = articles.Publish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedRevision: 1}); !errors.Is(e, media.ErrForbidden) {
					t.Fatal("published private bytes", e)
				}
				a, e = service.Update(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedGeneration: 1, Visibility: "public"})
				if e != nil {
					t.Fatal(e)
				}
				if e = articles.Publish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedRevision: 1}); e != nil {
					t.Fatal(e)
				}
				if _, e = service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, AssetID: a.ID, Name: a.Name, Size: 3, ExpectedGeneration: a.Generation}); !errors.Is(e, media.ErrInvalid) {
					t.Fatal("public replacement lacked confirmation", e)
				}
				cmd := media.UploadCommand{ActorID: owner, OrganizationID: org, AssetID: a.ID, Name: a.Name, Size: 3, ExpectedGeneration: a.Generation, ConfirmPublicReplacement: true}
				u1, e := service.Begin(f.ctx, cmd)
				if e != nil {
					t.Fatal(e)
				}
				u2, e := service.Begin(f.ctx, cmd)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = service.UploadBytes(f.ctx, owner, org, u1.ID, strings.NewReader("new")); e != nil {
					t.Fatal(e)
				}
				if _, e = service.UploadBytes(f.ctx, owner, org, u2.ID, strings.NewReader("bad")); !errors.Is(e, media.ErrConflict) {
					t.Fatal("stale replacement overwrote", e)
				}
				current, stream, e := service.Open(f.ctx, "", "", a.ID, true)
				if e != nil {
					t.Fatal(e)
				}
				data, e := io.ReadAll(stream)
				_ = stream.Close()
				if e != nil || string(data) != "new" || current.Generation != 3 {
					t.Fatal("new pointer lost", current, string(data), e)
				}
				broken, _ := media.New(brokenMediaWork{work}, blobs, media.Limits{MaxFileBytes: 200, QuotaBytes: 1000, UploadTimeout: time.Minute})
				cmd.ExpectedGeneration = current.Generation
				for _, malformed := range []string{"x", "too long"} {
					attempt, e := service.Begin(f.ctx, cmd)
					if e != nil {
						t.Fatal(e)
					}
					if _, e = service.UploadBytes(f.ctx, owner, org, attempt.ID, strings.NewReader(malformed)); e == nil {
						t.Fatal("mismatched body committed")
					}
				}
				u, e := service.Begin(f.ctx, cmd)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = broken.UploadBytes(f.ctx, owner, org, u.ID, strings.NewReader("bad")); e == nil {
					t.Fatal("failed audit committed pointer")
				}
				got, e := service.Get(f.ctx, owner, org, a.ID)
				if e != nil || got.Generation != 3 {
					t.Fatal("audit failure mutated visible attachment", got, e)
				}
				if _, e = service.Update(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedGeneration: 3, Visibility: "private"}); !errors.Is(e, media.ErrReferenced) {
					t.Fatal("public reference became private", e)
				}
				refs, e := service.References(f.ctx, owner, org, a.ID)
				if e != nil || len(refs) < 2 {
					t.Fatal("missing history/published references", refs, e)
				}
				other := upload("free")
				badContent := content.New(failedContentWork{assembly.NewContentWork(f.db, nil)}, contentinfra.NewStore(f.db))
				if _, e = badContent.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Rollback", Slug: "rollback", Body: "[free](asset:" + other.ID + ")", Visibility: "organization"}); e == nil {
					t.Fatal("audit failure accepted article")
				}
				if e = service.Delete(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: other.ID, ExpectedGeneration: 1}); e != nil {
					t.Fatal("rolled back article left reference", e)
				}
				article, e = articles.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: article.ID})
				if e != nil {
					t.Fatal(e)
				}
				if e = articles.Delete(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedVersion: article.Version}); e != nil {
					t.Fatal(e)
				}
				if e = service.Delete(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedGeneration: 3}); e != nil {
					t.Fatal("removed content still pins file", e)
				}
				image, _ := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+a6SAAAAAASUVORK5CYII=")
				imageUpload, e := service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "logo.png", Size: int64(len(image))})
				if e != nil {
					t.Fatal(e)
				}
				logo, e := service.UploadBytes(f.ctx, owner, org, imageUpload.ID, strings.NewReader(string(image)))
				if e != nil {
					t.Fatal(e)
				}
				settings := content.Site{Title: "Site", LogoAssetID: logo.ID, BrandColor: "#2563eb", Theme: "system", Version: 1}
				if e = articles.SaveSite(f.ctx, owner, org, settings); !errors.Is(e, media.ErrForbidden) {
					t.Fatal("private site image accepted", e)
				}
				logo, e = service.Update(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: logo.ID, ExpectedGeneration: 1, Visibility: "public"})
				if e != nil {
					t.Fatal(e)
				}
				if e = badContent.SaveSite(f.ctx, owner, org, settings); e == nil {
					t.Fatal("failed site audit committed")
				}
				if refs, e := service.References(f.ctx, owner, org, logo.ID); e != nil || len(refs) != 0 {
					t.Fatal("rolled back site left references", refs, e)
				}
				if e = articles.SaveSite(f.ctx, owner, org, settings); e != nil {
					t.Fatal(e)
				}
				if e = articles.SaveSite(f.ctx, owner, org, settings); !errors.Is(e, content.ErrConflict) {
					t.Fatal("stale site version overwritten", e)
				}
				if e = service.Delete(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: logo.ID, ExpectedGeneration: logo.Generation}); !errors.Is(e, media.ErrReferenced) {
					t.Fatal("site image deleted", e)
				}
				settings.Version = 2
				settings.LogoAssetID = ""
				if e = articles.SaveSite(f.ctx, owner, org, settings); e != nil {
					t.Fatal(e)
				}
				if e = service.Delete(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: logo.ID, ExpectedGeneration: logo.Generation}); e != nil {
					t.Fatal(e)
				}
			})
		}
	}
}
func TestMediaAdmissionIsAtomicAndCancellationReleasesLogicalQuota(t *testing.T) {
	f := organizationFixture(t, "sqlite")
	org, owner := organizationOwner(t, f)
	service, e := media.New(assembly.NewMediaWork(f.db, nil), mediaBytes(t, "local"), media.Limits{MaxFileBytes: 10, QuotaBytes: 10, UploadTimeout: time.Minute})
	if e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	uploads := make(chan media.UploadView, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			u, e := service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "a.txt", Size: 10})
			results <- e
			if e == nil {
				uploads <- u
			}
		})
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, media.ErrQuota) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal(success, conflict)
	}
	u := <-uploads
	if e = service.CancelUpload(f.ctx, owner, org, u.ID); e != nil {
		t.Fatal(e)
	}
	next, e := service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "b.txt", Size: 10})
	if e != nil {
		t.Fatal("cancel retained logical quota", e)
	}
	if _, e = service.UploadBytes(f.ctx, owner, org, next.ID, strings.NewReader("short")); !errors.Is(e, media.ErrInvalid) {
		t.Fatal("wrong byte count accepted", e)
	}
	var pool struct{ UsedBytes, ReservedBytes, StagingBytes int64 }
	if e = f.db.Table("media_pools").Where("organization_id = ?", org).Take(&pool).Error; e != nil || pool.UsedBytes != 0 || pool.ReservedBytes != 0 || pool.StagingBytes != 20 {
		t.Fatal("staging accounting", pool, e)
	}
	if e = f.db.Table("media_objects").Where("retired_at IS NOT NULL").Update("retired_at", time.Now().UTC().Add(-31*time.Minute)).Error; e != nil {
		t.Fatal(e)
	}
	if e = service.Sweep(f.ctx); e != nil {
		t.Fatal(e)
	}
	if e = f.db.Table("media_pools").Where("organization_id = ?", org).Take(&pool).Error; e != nil || pool.StagingBytes != 0 {
		t.Fatal("cleanup leaked staging quota", pool, e)
	}
	if _, e = service.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "after-cleanup.txt", Size: 10}); e != nil {
		t.Fatal("cleanup did not restore capacity", e)
	}
}
