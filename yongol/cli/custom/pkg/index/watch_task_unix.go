//go:build !windows

package index

import (
	"errors"
	"os"
	"syscall"
)

func lockWatchUnix(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return errWatchRunning
	}
	return err
}

func init() { lockFile = lockWatchUnix }
