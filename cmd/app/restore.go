package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/spf13/cobra"
)

func newRestoreCommand() *cobra.Command {
	options := appoptions.NewOptions()
	var source string
	command := &cobra.Command{Use: "restore", Short: "Restore a verified SQLite/object archive into an empty environment", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) (resultErr error) {
		cfg, _, err := options.Load(cmd)
		if err != nil {
			return err
		}
		if cfg.Database.Driver != "sqlite" {
			return errors.New("restore requires SQLite; PostgreSQL needs its coordinated external database procedure")
		}
		lease, err := database.AcquireSQLiteMaintenance(cfg.Database.Path, true)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, lease.Close()) }()
		manifest, root, err := readBackupArchive(cmd.Context(), source)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, root.Close()) }()
		bytes, err := openBackupBytes(cmd.Context(), cfg.Media)
		if err != nil {
			return err
		}
		defer func() { resultErr = errors.Join(resultErr, bytes.Close()) }()
		if err = restoreSQLiteArchive(cmd.Context(), root, manifest, bytes, cfg.Database.Path); err != nil {
			return err
		}
		fmt.Fprintln(cmd.OutOrStdout(), "SQLite and actual objects restored and SHA-256 checked. Supply the original encryption keys through the separate secured channel before starting workers; no key is contained in this archive.")
		return nil
	}}
	options.AddFlags(command)
	command.Flags().StringVar(&source, "source", "", "Completed recovery archive directory")
	if err := command.MarkFlagRequired("source"); err != nil {
		panic(err)
	}
	return command
}

func readBackupArchive(ctx context.Context, path string) (manifest backupManifest, root *os.Root, resultErr error) {
	root, resultErr = os.OpenRoot(path)
	if resultErr != nil {
		return
	}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, root.Close())
			root = nil
		}
	}()
	file, err := root.Open("manifest.json")
	if err != nil {
		resultErr = err
		return
	}
	data, err := io.ReadAll(io.LimitReader(backupContextReader{ctx, file}, maxManifestBytes+1))
	err = errors.Join(err, file.Close())
	if err != nil {
		resultErr = err
		return
	}
	if len(data) > maxManifestBytes {
		resultErr = errors.New("recovery manifest exceeds supported bound")
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&manifest); err != nil {
		resultErr = err
		return
	}
	if err = decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		resultErr = errors.New("recovery manifest contains trailing data")
		return
	}
	if manifest.Version != archiveVersion || manifest.CreatedAt.IsZero() || !manifest.KeysProtectedSeparately || manifest.Database.Size <= 0 || manifest.Database.Size > 1<<40 || len(manifest.Objects) > maxArchiveObjects {
		resultErr = errors.New("unsupported or incomplete recovery manifest")
		return
	}
	if err = verifyArchiveFile(ctx, root, "database.sqlite", manifest.Database); err != nil {
		resultErr = err
		return
	}
	previous := ""
	for _, object := range manifest.Objects {
		if !archiveObjectKey.MatchString(object.Key) || object.Key <= previous || object.Size < 0 || object.Size > 1<<30 || object.AssetID == "" || object.Generation < 1 {
			resultErr = errors.New("invalid or duplicate recovery byte generation")
			return
		}
		if err = verifyArchiveFile(ctx, root, "objects/"+object.Key, archiveFile{Size: object.Size, Digest: object.Digest}); err != nil {
			resultErr = err
			return
		}
		previous = object.Key
	}
	return
}

func verifyArchiveFile(ctx context.Context, root *os.Root, path string, expected archiveFile) (resultErr error) {
	digest, err := hex.DecodeString(expected.Digest)
	if err != nil || len(digest) != 32 {
		return errors.New("invalid recovery SHA-256")
	}
	file, err := root.Open(path)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, file.Close()) }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() != expected.Size {
		return errors.New("recovery file size or type mismatch")
	}
	return copyVerifiedArchiveFile(ctx, io.Discard, file, expected)
}

// restoreSQLiteArchive publishes the database only after all byte generations are restored; no existing environment is overwritten.
// restoreSQLiteArchive 仅在全部字节代次恢复后发布数据库；绝不覆盖既有环境，失败回收本次写入而非任意历史对象。
func restoreSQLiteArchive(ctx context.Context, root *os.Root, manifest backupManifest, bytes recoveryBytes, databasePath string) (resultErr error) {
	for _, path := range []string{databasePath, databasePath + "-wal", databasePath + "-shm"} {
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			if err != nil {
				return err
			}
			return errors.New("restore requires an absent database and WAL/SHM files")
		}
	}
	empty, err := bytes.Empty(ctx)
	if err != nil {
		return err
	}
	if !empty {
		return errors.New("restore requires a truly empty byte backend")
	}
	written := []string{}
	published := false
	committed := false
	defer func() {
		if committed {
			return
		}
		if published {
			resultErr = errors.Join(resultErr, os.Remove(databasePath))
		}
		cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		for _, key := range written {
			resultErr = errors.Join(resultErr, bytes.Delete(cleanup, key))
		}
	}()
	target, err := os.CreateTemp(filepath.Dir(databasePath), ".restore-database-*")
	if err != nil {
		return err
	}
	temporary := target.Name()
	defer func() { resultErr = errors.Join(resultErr, os.Remove(temporary)) }()
	snapshot, err := root.Open("database.sqlite")
	if err != nil {
		_ = target.Close()
		return err
	}
	copyErr := copyVerifiedArchiveFile(ctx, target, snapshot, manifest.Database)
	err = errors.Join(copyErr, snapshot.Close(), target.Sync(), target.Close())
	if err != nil {
		return err
	}
	if err = verifyRestoredInventory(ctx, temporary, manifest); err != nil {
		return err
	}
	for _, object := range manifest.Objects {
		source, err := root.Open("objects/" + object.Key)
		if err != nil {
			return err
		}
		written = append(written, object.Key)
		info, writeErr := bytes.Put(ctx, object.Key, "restored.bin", object.Size, source)
		err = errors.Join(writeErr, source.Close())
		if err != nil {
			return err
		}
		if info.Size != object.Size || info.Digest != object.Digest {
			return errors.New("restored object SHA-256 mismatch")
		}
	}
	// A same-filesystem hard link publishes atomically and fails if another file exists; Rename could overwrite it.
	// 同文件系统硬链接原子发布且遇到既有文件必失败；普通 Rename 可能覆盖既有目标。
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = os.Link(temporary, databasePath); err != nil {
		return err
	}
	published = true
	if err = syncBackupDirectory(filepath.Dir(databasePath)); err != nil {
		return err
	}
	committed = true
	return nil
}

func copyVerifiedArchiveFile(ctx context.Context, target io.Writer, source io.Reader, expected archiveFile) error {
	hash := sha256.New()
	count, err := io.Copy(io.MultiWriter(target, hash), io.LimitReader(backupContextReader{ctx, source}, expected.Size+1))
	if err != nil {
		return err
	}
	if count != expected.Size || hex.EncodeToString(hash.Sum(nil)) != expected.Digest {
		return errors.New("recovery file SHA-256 mismatch")
	}
	return nil
}
