package svc

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
)

// Use a private file for single-instance deployments. Publish only a complete key,
// so concurrent starters never overwrite each other's keys or read partial bytes.
// 单实例部署使用私有文件。仅在密钥写完后创建目标链接，避免并发启动覆盖或读取半成品。
func localKey(path, pattern string, beforeCreate func() error) (string, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if beforeCreate != nil {
			if err := beforeCreate(); err != nil {
				return "", err
			}
		}
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return "", err
		}
		var f *os.File
		f, err = os.CreateTemp(dir, pattern)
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
		var directory *os.File
		directory, err = os.Open(dir)
		if err != nil {
			return "", err
		}
		if err := errors.Join(directory.Sync(), directory.Close()); err != nil {
			return "", err
		}
		info, err = os.Lstat(path)
	}
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() != 44 {
		return "", errors.New("invalid encryption key file or permissions")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !os.SameFile(info, current) || current.Mode().Perm()&0077 != 0 {
		return "", errors.New("unsafe encryption key file")
	}
	b, err := io.ReadAll(io.LimitReader(f, 45))
	return string(b), err
}

const accessKeyEnv = "KNOWLEDGE_CORE_ACCESS_ENCRYPTION_KEY"

func accessKey(db config.DatabaseConfig, beforeCreate func() error) ([]byte, error) {
	secret := os.Getenv(accessKeyEnv)
	if secret == "" {
		path := filepath.Join("data", "knowledge-core.access-key")
		if db.Driver == "sqlite" {
			path = db.Path + ".access-key"
		}
		var err error
		secret, err = localKey(path, ".kc-access-*", beforeCreate)
		if err != nil {
			return nil, err
		}
	}
	key, err := base64.StdEncoding.DecodeString(secret)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid access encryption key: expected 32 bytes encoded as Base64")
	}
	return key, nil
}
