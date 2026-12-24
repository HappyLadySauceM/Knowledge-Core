package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
	"golang.org/x/sys/unix"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

const updatesDir = "/var/lib/knowledge-core/updates"
const backupDir = "/var/lib/knowledge-core/backups"
const cacheDir = "/var/lib/knowledge-core/cache"

type buildInfo struct {
	Version string `json:"version"`
	Commit  string `json:"commit"`
}

func readBuild(dir string) (buildInfo, error) {
	var build buildInfo
	raw, err := os.ReadFile(dir + "/manifest.json")
	if err != nil {
		return build, err
	}
	if json.Unmarshal(raw, &build) != nil || !semver.IsValid(build.Version) || len(build.Commit) != 40 {
		return build, errors.New("invalid build metadata")
	}
	var web buildInfo
	raw, err = os.ReadFile(dir + "/web/public/build-info.json")
	if err != nil || json.Unmarshal(raw, &web) != nil || web != build {
		return build, errors.New("mismatched Web build")
	}
	for _, name := range []string{"/api/knowledge-core", "/web/server.js"} {
		if f, err := os.Stat(dir + name); err != nil || !f.Mode().IsRegular() {
			return build, errors.New("incomplete build")
		}
	}
	return build, nil
}

func checkSpace(dir string, size int64) error {
	var stat unix.Statfs_t
	if err := unix.Statfs(dir, &stat); err != nil {
		return err
	}
	if int64(stat.Bavail)*stat.Bsize < size+64<<20 {
		return errors.New("insufficient free space")
	}
	return nil
}

// Extract only ordinary files inside an empty private directory. Never restore owners or special mode bits.
// 只向空的私有目录解包普通文件，不继承归档中的属主和特殊权限位。
func unpackRelease(ctx context.Context, src io.Reader, dir string) error {
	gz, err := gzip.NewReader(backupContextReader{ctx, src})
	if err != nil {
		return err
	}
	defer gz.Close()
	const maxSize = 4 << 30
	stream := &io.LimitedReader{R: gz, N: maxSize}
	tr := tar.NewReader(stream)
	for i := 0; i < 150000; i++ {
		h, err := tr.Next()
		if err == io.EOF {
			_, err = io.Copy(io.Discard, stream)
			if stream.N == 0 {
				return errors.New("expanded release too large")
			}
			return err
		}
		if err != nil {
			return err
		}
		name := strings.TrimSuffix(h.Name, "/")
		top, _, _ := strings.Cut(name, "/")
		if !fs.ValidPath(name) || (name != "manifest.json" && top != "api" && top != "web" && top != "sql") {
			return errors.New("invalid release path")
		}
		path := filepath.Join(dir, name)
		switch h.Typeflag {
		case tar.TypeDir:
			if err = os.MkdirAll(path, 0755); err != nil {
				return err
			}
		case tar.TypeReg:
			if h.Size > stream.N {
				return errors.New("oversized release entry")
			}
			mode := os.FileMode(0644)
			if h.Mode&0111 != 0 {
				mode = 0755
			}
			f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if err = errors.Join(err, f.Close()); err != nil {
				return err
			}
		default:
			return errors.New("unsupported release entry")
		}
	}
	return errors.New("too many release entries")
}

func releaseMigrations(dir string) (map[string]string, error) {
	files, err := filepath.Glob(dir + "/sql/sqlite/*.sql")
	if err != nil || len(files) == 0 {
		return nil, errors.New("missing SQLite migrations")
	}
	hashes := map[string]string{}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		hashes[filepath.Base(file)] = fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))))
	}
	return hashes, nil
}

func publishDir(dir, dest string) error {
	if err := os.Symlink(cacheDir+"/"+filepath.Base(dest), dir+"/web/.next/cache"); err != nil {
		return err
	}
	if err := os.Chmod(dir, 0755); err != nil {
		return err
	}
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer f.Close()
	if err = unix.Syncfs(int(f.Fd())); err != nil {
		return err
	}
	if err = os.Rename(dir, dest); err != nil {
		return err
	}
	return syncBackupDirectory(filepath.Dir(dest))
}

func copySeed(ctx context.Context, dest string) error {
	dir, err := os.MkdirTemp(updatesDir, ".stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	err = filepath.WalkDir(seedDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if path == seedDir || d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		out := dir + strings.TrimPrefix(path, seedDir)
		if d.IsDir() {
			return os.Mkdir(out, 0755)
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		info, err := f.Stat()
		if err != nil {
			return err
		}
		w, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|info.Mode()&0111)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, f)
		return errors.Join(err, w.Close())
	})
	if err != nil {
		return err
	}
	if _, err = readBuild(dir); err != nil {
		return err
	}
	return publishDir(dir, dest)
}

func prepareRelease(ctx context.Context, old string, job version.Job) (bool, error) {
	file, err := os.CreateTemp(updatesDir, ".archive-")
	if err != nil {
		return false, err
	}
	defer file.Close()
	if err = os.Remove(file.Name()); err != nil {
		return false, err
	}
	r, err := version.Download(ctx, job.From, job.Target, file)
	if err != nil {
		return false, err
	}
	if err = checkSpace(updatesDir, r.Size*4); err != nil {
		return false, err
	}
	if _, err = file.Seek(0, 0); err != nil {
		return false, err
	}
	dir, err := os.MkdirTemp(updatesDir, ".stage-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	if err = unpackRelease(ctx, file, dir); err != nil {
		return false, err
	}
	build, err := readBuild(dir)
	if err != nil || build.Version != r.Version || build.Commit != r.Commit {
		return false, errors.New("release build mismatch")
	}
	hashes, err := releaseMigrations(dir)
	if err != nil || len(hashes) != len(r.Migrations.SQLite) {
		return false, errors.New("invalid migration inventory")
	}
	for _, m := range r.Migrations.SQLite {
		if hashes[m.Name] == "" || hashes[m.Name] != m.SHA256 {
			return false, errors.New("migration checksum mismatch")
		}
		delete(hashes, m.Name)
	}
	previous, err := releaseMigrations(old)
	if err != nil {
		return false, err
	}
	for _, m := range r.Migrations.SQLite {
		if previous[m.Name] == m.SHA256 {
			delete(previous, m.Name)
		}
	}
	if len(previous) != 0 {
		return false, errors.New("applied migration changed")
	}
	return r.RollbackCompatible, publishDir(dir, updatesDir+"/"+job.ID)
}
