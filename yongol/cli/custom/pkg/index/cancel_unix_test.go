//go:build !windows

package index

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"

	tm "github.com/tangine/tangine/go/pkg/tangine"
)

func TestTerminateStopsSync(t *testing.T) {
	if os.Getenv("MDMAN_TEST_TERM") != "" {
		err := Sync(tm.NewContext(), tm.Backing{tm.InSpec{Name: "retry-only", Value: false}})
		if errors.Is(err, errStopped) {
			os.Exit(130)
		}
		os.Exit(1)
	}
	f := stopFixture(t, 2000)
	t.Setenv("MDMAN_TEST_TERM", "1")
	cmd := exec.Command(os.Args[0], "-test.run=^TestTerminateStopsSync$")
	f.stopRunning(cmd, 2000, func() error { return cmd.Process.Signal(syscall.SIGTERM) })
}
