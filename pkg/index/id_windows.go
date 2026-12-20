package index

import (
	"fmt"
	"golang.org/x/sys/windows"
	"os"
)

func windowsIdentity(f *os.File) string {
	var s windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &s) != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d:%d:%d", s.VolumeSerialNumber, s.FileIndexHigh, s.FileIndexLow, s.CreationTime.Nanoseconds())
}

func init() { identity = windowsIdentity }
