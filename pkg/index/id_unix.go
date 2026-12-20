//go:build !windows

package index

import (
	"fmt"
	"os"
	"syscall"
)

func unixIdentity(f *os.File) string {
	info, e := f.Stat()
	if e != nil {
		return ""
	}
	s := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%d:%d", s.Dev, s.Ino)
}

func init() { identity = unixIdentity }
