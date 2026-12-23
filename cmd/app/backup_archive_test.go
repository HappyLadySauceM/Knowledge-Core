package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
)

type failingRestoreBytes struct {
	recoveryBytes
	puts int
}

func (b *failingRestoreBytes) Put(ctx context.Context, key, name string, size int64, body io.Reader) (media.ObjectInfo, error) {
	info, err := b.recoveryBytes.Put(ctx, key, name, size, body)
	b.puts++
	if err == nil && b.puts == 2 {
		err = errors.New("injected failure after actual byte write")
	}
	return info, err
}

func TestSQLiteArchiveCopiesVerifiedCurrentAndStagedBytesAndCleansFailure(t *testing.T) {
	ctx := context.Background()
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "source.db")
	cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "source-bytes")
	service, err := svc.NewServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Username: "Owner", Email: "archive@example.com", Password: "Long!ArchiveOwner97", DisplayName: "Archive owner", OrganizationName: "Archive organization"})
	if err != nil {
		t.Fatal(err)
	}
	begin := func(name, body, id string, generation int64) media.UploadView {
		t.Helper()
		reservation, err := service.Media.Begin(ctx, media.UploadCommand{OrganizationID: owner.OrganizationID, ActorID: owner.UserID, Name: name, Size: int64(len(body)), AssetID: id, ExpectedGeneration: generation})
		if err != nil {
			t.Fatal(err)
		}
		return reservation
	}
	first := begin("source.txt", "first generation", "", 0)
	asset, err := service.Media.UploadBytes(ctx, owner.UserID, owner.OrganizationID, first.ID, strings.NewReader("first generation"))
	if err != nil {
		t.Fatal(err)
	}
	replacement := begin("source.txt", "current generation", asset.ID, 1)
	asset, err = service.Media.UploadBytes(ctx, owner.UserID, owner.OrganizationID, replacement.ID, strings.NewReader("current generation"))
	if err != nil {
		t.Fatal(err)
	}
	document, err := service.Content.Create(ctx, content.ArticleCommand{OrganizationID: owner.OrganizationID, ActorID: owner.UserID, Title: "Restored references", Slug: "restored-references", Body: "[byte reference](asset:" + asset.ID + ")", Visibility: "private"})
	if err != nil {
		t.Fatal(err)
	}
	staged := begin("pending.txt", "verified pending", "", 0)
	if _, err = service.Media.StageUpload(ctx, owner.UserID, owner.OrganizationID, staged.ID, strings.NewReader("verified pending")); err != nil {
		t.Fatal(err)
	}
	pending := begin("unwritten.txt", "not uploaded", "", 0)
	_ = pending
	destination := filepath.Join(t.TempDir(), "recovery")
	t.Setenv("KNOWLEDGE_CORE_MEDIA_LOCAL_ROOT", cfg.Media.LocalRoot)
	command := newBackupCommand()
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"--sqlite-path", cfg.Database.Path, "--destination", destination})
	if err = command.Execute(); !errors.Is(err, database.ErrSQLiteMaintenanceBusy) {
		t.Fatal("live service backup was not excluded", err)
	}
	if err = service.Close(); err != nil {
		t.Fatal(err)
	}
	command = newBackupCommand()
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"--sqlite-path", cfg.Database.Path, "--destination", destination, "--cache-driver", "redis", "--redis-port", "1"})
	if err = command.Execute(); err != nil {
		t.Fatal("archive depended on unavailable cache", err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest backupManifest
	if err = json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Version != 1 || !manifest.KeysProtectedSeparately || len(manifest.Objects) != 2 {
		t.Fatal("required generation inventory incorrect", manifest)
	}
	snapshot, err := digestArchiveFile(ctx, filepath.Join(destination, "database.sqlite"))
	if err != nil || snapshot != manifest.Database {
		t.Fatal("database hash incorrect", snapshot, err)
	}
	for _, object := range manifest.Objects {
		copied, err := digestArchiveFile(ctx, filepath.Join(destination, "objects", object.Key))
		if err != nil || copied.Size != object.Size || copied.Digest != object.Digest {
			t.Fatal("actual archived bytes mismatch", object, err)
		}
		if object.UploadID == "" && (object.AssetID != asset.ID || object.Generation != 2) {
			t.Fatal("retired generation was copied", object)
		}
	}
	// A corrupt object cannot produce a completion manifest or keep the maintenance barrier locked.
	// 损坏对象不能产生完成归档；失败后清理输出并释放维护屏障，允许明确重试。
	target := manifest.Objects[0]
	original, err := os.ReadFile(filepath.Join(cfg.Media.LocalRoot, target.Key))
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cfg.Media.LocalRoot, target.Key), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	failed := filepath.Join(t.TempDir(), "failed")
	command = newBackupCommand()
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"--sqlite-path", cfg.Database.Path, "--destination", failed})
	if err = command.Execute(); err == nil {
		t.Fatal("corrupt bytes archived")
	}
	if _, err = os.Stat(failed); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed archive remained published", err)
	}
	if err = os.WriteFile(filepath.Join(cfg.Media.LocalRoot, target.Key), original, 0600); err != nil {
		t.Fatal(err)
	}
	lease, err := database.AcquireSQLiteMaintenance(cfg.Database.Path, true)
	if err != nil {
		t.Fatal("failed archive retained barrier", err)
	}
	if err = lease.Close(); err != nil {
		t.Fatal(err)
	}
	db, pool, err := database.Open(ctx, cfg.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	bytes, err := openBackupBytes(ctx, cfg.Media)
	if err != nil {
		t.Fatal(err)
	}
	defer bytes.Close()
	if err = createSQLiteArchive(ctx, db, pool, bytes, failed); err != nil {
		t.Fatal("explicit retry failed", err)
	}
	if err = createSQLiteArchive(ctx, db, pool, bytes, failed); err == nil {
		t.Fatal("existing archive overwritten")
	}
	// Inventory omissions fail before installing SQL or any object, even when the remaining files hash correctly.
	// 即使其余文件哈希正确，漏列代次也须在安装 SQL/对象之前拒绝。
	completeData, err := os.ReadFile(filepath.Join(failed, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var omitted backupManifest
	if err = json.Unmarshal(completeData, &omitted); err != nil {
		t.Fatal(err)
	}
	omitted.Objects = omitted.Objects[:1]
	badData, _ := json.Marshal(omitted)
	if err = os.WriteFile(filepath.Join(failed, "manifest.json"), badData, 0600); err != nil {
		t.Fatal(err)
	}
	missingDatabase := filepath.Join(t.TempDir(), "must-remain-absent.db")
	missingBytes := filepath.Join(t.TempDir(), "must-remain-empty")
	t.Setenv("KNOWLEDGE_CORE_MEDIA_LOCAL_ROOT", missingBytes)
	rejected := newRestoreCommand()
	rejected.SetOut(io.Discard)
	rejected.SetErr(io.Discard)
	rejected.SetArgs([]string{"--source", failed, "--sqlite-path", missingDatabase})
	if err = rejected.Execute(); err == nil {
		t.Fatal("missing byte generation accepted")
	}
	if _, err = os.Stat(missingDatabase); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("invalid archive installed database", err)
	}
	if entries, err := os.ReadDir(missingBytes); err != nil || len(entries) != 0 {
		t.Fatal("invalid archive wrote objects", entries, err)
	}
	if err = os.WriteFile(filepath.Join(failed, "manifest.json"), completeData, 0600); err != nil {
		t.Fatal(err)
	}
	partialConfig := cfg.Media
	partialConfig.LocalRoot = filepath.Join(t.TempDir(), "partial-bytes")
	partialBytes, err := openBackupBytes(ctx, partialConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer partialBytes.Close()
	parsed, root, err := readBackupArchive(ctx, failed)
	if err != nil {
		t.Fatal(err)
	}
	partialDatabase := filepath.Join(t.TempDir(), "partial.db")
	if err = restoreSQLiteArchive(ctx, root, parsed, &failingRestoreBytes{recoveryBytes: partialBytes}, partialDatabase); err == nil {
		t.Fatal("injected transfer failure succeeded")
	}
	if err = root.Close(); err != nil {
		t.Fatal(err)
	}
	if empty, err := partialBytes.Empty(ctx); err != nil || !empty {
		t.Fatal("failed transfer kept copied byte generations", empty, err)
	}
	if _, err = os.Stat(partialDatabase); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed transfer published database", err)
	}
	restoredConfig := cfg
	restoredConfig.Database.Path = filepath.Join(t.TempDir(), "restored.db")
	restoredConfig.Media.LocalRoot = filepath.Join(t.TempDir(), "restored-bytes")
	t.Setenv("KNOWLEDGE_CORE_MEDIA_LOCAL_ROOT", restoredConfig.Media.LocalRoot)
	restore := newRestoreCommand()
	restore.SetOut(io.Discard)
	restore.SetErr(io.Discard)
	restore.SetArgs([]string{"--source", failed, "--sqlite-path", restoredConfig.Database.Path, "--cache-driver", "redis", "--redis-port", "1"})
	if err = restore.Execute(); err != nil {
		t.Fatal("empty-environment restoration failed", err)
	}
	restored, err := svc.NewServiceContext(ctx, restoredConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if _, err = restored.Identity.Login(ctx, identity.LoginCommand{Identifier: "archive@example.com", Password: "Long!ArchiveOwner97"}); err != nil {
		t.Fatal("restored identity did not authenticate", err)
	}
	got, err := restored.Media.Get(ctx, owner.UserID, owner.OrganizationID, asset.ID)
	if err != nil || got.Generation != 2 {
		t.Fatal("asset metadata was not restored", got, err)
	}
	article, err := restored.Content.Get(ctx, content.ArticleQuery{OrganizationID: owner.OrganizationID, ActorID: owner.UserID, ID: document.ID})
	if err != nil || article.Body != document.Body {
		t.Fatal("article reference was not restored", article, err)
	}
	if err = restored.Media.Delete(ctx, media.Mutation{OrganizationID: owner.OrganizationID, ActorID: owner.UserID, ID: asset.ID, ExpectedGeneration: 2}); !errors.Is(err, media.ErrReferenced) {
		t.Fatal("restored references did not protect bytes", err)
	}
	committed, err := restored.Media.CommitUpload(ctx, owner.UserID, owner.OrganizationID, staged.ID)
	if err != nil || committed.ID != staged.AssetID {
		t.Fatal("verified pending bytes were not restored", committed, err)
	}
}
