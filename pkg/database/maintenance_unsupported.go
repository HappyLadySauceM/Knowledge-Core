//go:build !linux && !darwin && !freebsd && !openbsd && !netbsd && !dragonfly && !windows

package database

import (
	"errors"
	"os"
)

func lockSQLiteFile(_ *os.File, _ bool) error {
	return errors.New("SQLite maintenance locking is unsupported on this platform")
}
