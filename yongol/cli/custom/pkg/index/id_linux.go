package index

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// Not every file system keeps the creation time. A Windows drive mounted in
// WSL does not.
func linuxBirth(f *os.File) string {
	var s unix.Statx_t
	err := unix.Statx(int(f.Fd()), "", unix.AT_EMPTY_PATH, unix.STATX_BTIME, &s)
	if err != nil || s.Mask&unix.STATX_BTIME == 0 || s.Btime.Sec == 0 && s.Btime.Nsec == 0 {
		return ""
	}
	return fmt.Sprintf("%d", s.Btime.Sec*1e9+int64(s.Btime.Nsec))
}

func init() { birth = linuxBirth }
