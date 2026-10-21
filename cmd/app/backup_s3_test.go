package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

func TestSQLiteS3ArchiveRestoresActualBytesIntoIndependentEmptyBucket(t *testing.T) {
	endpoint := os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_ENDPOINT")
	if endpoint == "" {
		t.Skip("isolated S3 environment not configured")
	}
	access, secret := os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_ACCESS_KEY"), os.Getenv("KNOWLEDGE_CORE_MEDIA_TEST_S3_SECRET_KEY")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	client, err := minio.New(endpoint, &minio.Options{Creds: credentials.NewStaticV4(access, secret, ""), Secure: false})
	if err != nil {
		t.Fatal(err)
	}
	sourceBucket := fmt.Sprintf("kc-archive-%d", time.Now().UnixNano())
	targetBucket := sourceBucket + "-restored"
	for _, bucket := range []string{sourceBucket, targetBucket} {
		if err = client.MakeBucket(ctx, bucket, minio.MakeBucketOptions{}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(context.Background(), 15*time.Second)
			defer stop()
			for object := range client.ListObjects(cleanup, bucket, minio.ListObjectsOptions{Recursive: true}) {
				if object.Err == nil {
					_ = client.RemoveObject(cleanup, bucket, object.Key, minio.RemoveObjectOptions{})
				}
			}
			_ = client.RemoveBucket(cleanup, bucket)
		})
	}
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "source.db")
	cfg.Media.Driver = "s3"
	cfg.Media.S3Endpoint = endpoint
	cfg.Media.S3AccessKey = access
	cfg.Media.S3SecretKey = secret
	cfg.Media.S3Secure = false
	cfg.Media.S3Bucket = sourceBucket
	source, err := svc.NewServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = source.Close() })
	owner, err := source.Identity.InitializeOwner(ctx, identity.InitializeCommand{Username: "Owner", Email: "s3-recovery@example.com", Password: "Long!ArchiveOwner97", DisplayName: "S3 recovery", OrganizationName: "S3 recovery"})
	if err != nil {
		t.Fatal(err)
	}
	const body = "actual S3 bytes, not a bucket address"
	upload, err := source.Media.Begin(ctx, media.UploadCommand{OrganizationID: owner.OrganizationID, ActorID: owner.UserID, Name: "recovery.txt", Size: int64(len(body))})
	if err != nil {
		t.Fatal(err)
	}
	asset, err := source.Media.UploadBytes(ctx, owner.UserID, owner.OrganizationID, upload.ID, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	if err = source.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("KNOWLEDGE_CORE_MEDIA_DRIVER", "s3")
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_ENDPOINT", endpoint)
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_ACCESS_KEY", access)
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_SECRET_KEY", secret)
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_SECURE", "false")
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_BUCKET", sourceBucket)
	archive := filepath.Join(t.TempDir(), "s3-archive")
	backup := newBackupCommand()
	backup.SetOut(io.Discard)
	backup.SetErr(io.Discard)
	backup.SetArgs([]string{"--sqlite-path", cfg.Database.Path, "--destination", archive})
	if err = backup.Execute(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(archive, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest backupManifest
	if err = json.Unmarshal(data, &manifest); err != nil || len(manifest.Objects) != 1 {
		t.Fatal(manifest, err)
	}
	if err = client.RemoveObject(ctx, sourceBucket, manifest.Objects[0].Key, minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	restoredConfig := cfg
	restoredConfig.Database.Path = filepath.Join(t.TempDir(), "restored.db")
	restoredConfig.Media.S3Bucket = targetBucket
	t.Setenv("KNOWLEDGE_CORE_MEDIA_S3_BUCKET", targetBucket)
	restore := func() error {
		command := newRestoreCommand()
		command.SetOut(io.Discard)
		command.SetErr(io.Discard)
		command.SetArgs([]string{"--sqlite-path", restoredConfig.Database.Path, "--source", archive})
		return command.Execute()
	}
	if _, err = client.PutObject(ctx, targetBucket, "preexisting", strings.NewReader("keep"), 4, minio.PutObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = restore(); err == nil {
		t.Fatal("nonempty bucket was overwritten")
	}
	if _, err = os.Stat(restoredConfig.Database.Path); !os.IsNotExist(err) {
		t.Fatal("nonempty target installed database", err)
	}
	if err = client.RemoveObject(ctx, targetBucket, "preexisting", minio.RemoveObjectOptions{}); err != nil {
		t.Fatal(err)
	}
	if err = restore(); err != nil {
		t.Fatal(err)
	}
	restored, err := svc.NewServiceContext(ctx, restoredConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	metadata, stream, err := restored.Media.Open(ctx, owner.UserID, owner.OrganizationID, asset.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	actual, err := io.ReadAll(stream)
	if err != nil || string(actual) != body || metadata.Generation != 1 {
		t.Fatal("S3 restore did not copy actual bytes", string(actual), metadata, err)
	}
}
