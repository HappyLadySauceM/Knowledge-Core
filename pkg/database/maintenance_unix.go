//go:build linux || darwin || freebsd || openbsd || netbsd || dragonfly

package database

import (
	"golang.org/x/sys/unix"
	"os"
)

func lockSQLiteFile(file *os.File, exclusive bool) error {
	mode := unix.LOCK_SH | unix.LOCK_NB
	if exclusive {
		mode = unix.LOCK_EX | unix.LOCK_NB
	}
	return unix.Flock(int(file.Fd()), mode)
}
