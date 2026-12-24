//go:build !windows

package index

import (
	"errors"
	"os"
	"syscall"
)

func lockFileUnix(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errFileLocked
	}
	return err
}

func init() { lockFile = lockFileUnix }
