//go:build !windows

package index

import (
	"fmt"
	"os"
	"syscall"
)

// birth returns "" when the creation time is unknown.
var birth = func(*os.File) string { return "" }

func unixIdentity(f *os.File) string {
	info, e := f.Stat()
	if e != nil {
		return ""
	}
	s := info.Sys().(*syscall.Stat_t)
	number := fmt.Sprintf("%d:%d", s.Dev, s.Ino)
	if created := birth(f); created != "" {
		number += ":" + created
	}
	return number
}

func init() { identity = unixIdentity }
