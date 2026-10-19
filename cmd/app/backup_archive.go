package app

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediacontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"gorm.io/gorm"
)

const archiveVersion = 1
const maxArchiveObjects = 100000
const maxManifestBytes = 32 << 20

var archiveObjectKey = regexp.MustCompile(`^[a-f0-9]{8}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{4}-[a-f0-9]{12}$`)

type archiveFile struct {
	Size   int64  `json:"size"`
	Digest string `json:"sha256"`
}
type backupManifest struct {
	Version                 int                           `json:"version"`
	CreatedAt               time.Time                     `json:"created_at"`
	Database                archiveFile                   `json:"database"`
	Objects                 []mediacontracts.BackupObject `json:"objects"`
	KeysProtectedSeparately bool                          `json:"keys_protected_separately"`
}

type recoveryBytes interface {
	media.BlobStore
	Empty(context.Context) (bool, error)
}

func openBackupBytes(ctx context.Context, cfg config.MediaConfig) (recoveryBytes, error) {
	return assembly.OpenMediaRecoveryBytes(ctx, cfg)
}

type backupContextReader struct {
	context context.Context
	reader  io.Reader
}

func (r backupContextReader) Read(p []byte) (int, error) {
	if err := r.context.Err(); err != nil {
		return 0, err
	}
	return r.reader.Read(p)
}

func digestArchiveFile(ctx context.Context, path string) (out archiveFile, err error) {
	file, err := os.Open(path)
	if err != nil {
		return out, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	hash := sha256.New()
	out.Size, err = io.Copy(hash, backupContextReader{ctx, file})
	out.Digest = hex.EncodeToString(hash.Sum(nil))
	return
}

func copyArchiveObject(ctx context.Context, bytes media.BlobStore, destination string, object mediacontracts.BackupObject) (resultErr error) {
	if !archiveObjectKey.MatchString(object.Key) || object.Size < 0 || object.Size > 1<<30 || len(object.Digest) != 64 {
		return errors.New("invalid byte generation in backup inventory")
	}
	source, err := bytes.Open(ctx, object.Key)
	if err != nil {
		return fmt.Errorf("required backup object unavailable: %w", err)
	}
	defer func() { resultErr = errors.Join(resultErr, source.Close()) }()
	target, err := os.OpenFile(filepath.Join(destination, "objects", object.Key), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, target.Close()) }()
	hash := sha256.New()
	size, err := io.Copy(io.MultiWriter(target, hash), io.LimitReader(backupContextReader{ctx, source}, object.Size+1))
	if err != nil {
		return err
	}
	if size != object.Size || hex.EncodeToString(hash.Sum(nil)) != object.Digest {
		return errors.New("backup object size or SHA-256 mismatch")
	}
	return target.Sync()
}

// createSQLiteArchive writes its completion manifest last, only after the actual SQL and required bytes have been checked.
// createSQLiteArchive 仅在实际数据库及所需字节均校验后写完成清单；调用者必须一直持有独占维护屏障。
func createSQLiteArchive(ctx context.Context, db *gorm.DB, pool *sql.DB, bytes media.BlobStore, destination string) (resultErr error) {
	destination, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	if err = os.Mkdir(destination, 0700); err != nil {
		return err
	}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, os.RemoveAll(destination))
		}
	}()
	if err = os.Mkdir(filepath.Join(destination, "objects"), 0700); err != nil {
		return err
	}
	databasePath := filepath.Join(destination, "database.sqlite")
	if err = sqlitemigrations.Backup(ctx, pool, databasePath); err != nil {
		return err
	}
	file, err := os.OpenFile(databasePath, os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	err = errors.Join(file.Sync(), file.Close())
	if err != nil {
		return err
	}
	snapshot, err := digestArchiveFile(ctx, databasePath)
	if err != nil {
		return err
	}
	if snapshot.Size <= 0 || snapshot.Size > 1<<40 {
		return errors.New("database snapshot exceeds supported recovery bound")
	}
	manifest := backupManifest{Version: archiveVersion, CreatedAt: time.Now().UTC(), Database: snapshot, Objects: []mediacontracts.BackupObject{}, KeysProtectedSeparately: true}
	store := assembly.MediaBackupReader(db)
	after := ""
	for {
		objects, err := store.BackupObjects(ctx, after, 500)
		if err != nil {
			return err
		}
		if len(objects) == 0 {
			break
		}
		if len(manifest.Objects)+len(objects) > maxArchiveObjects {
			return errors.New("backup inventory exceeds supported archive bound")
		}
		for _, object := range objects {
			if object.Key <= after {
				return errors.New("unordered backup inventory")
			}
			if err = copyArchiveObject(ctx, bytes, destination, object); err != nil {
				return err
			}
			manifest.Objects = append(manifest.Objects, object)
			after = object.Key
		}
	}
	if err = verifyRestoredInventory(ctx, databasePath, manifest); err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	if len(data) > maxManifestBytes {
		return errors.New("backup manifest exceeds archive bound")
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	// File fsync does not persist directory entries; protect object names before the completion marker.
	// 文件同步不持久化目录项，必须先保护对象名称再写完成清单。
	if err = syncBackupDirectory(filepath.Join(destination, "objects")); err != nil {
		return err
	}
	complete, err := os.OpenFile(filepath.Join(destination, "manifest.json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := complete.Write(data)
	err = errors.Join(writeErr, complete.Sync(), complete.Close())
	if err != nil {
		return err
	}
	directory, err := os.Open(destination)
	if err != nil {
		return err
	}
	if err = errors.Join(directory.Sync(), directory.Close()); err != nil {
		return err
	}
	return syncBackupDirectory(filepath.Dir(destination))
}

func syncBackupDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}
