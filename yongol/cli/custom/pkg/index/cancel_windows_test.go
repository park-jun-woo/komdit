package index

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"testing"
	"time"

	tm "github.com/tangine/tangine/go/pkg/tangine"
	"golang.org/x/sys/windows"
)

type consoleContext struct {
	tm.Context
	signalContext
}

type signalContext interface {
	Deadline() (time.Time, bool)
	Done() <-chan struct{}
	Err() error
	Value(any) any
}

// Go turns Ctrl+Break into the same os.Interrupt as Ctrl+C. Only Ctrl+Break
// can be sent to a single process group.
func TestConsoleBreakStopsSync(t *testing.T) {
	if os.Getenv("MDMAN_TEST_BREAK") != "" {
		ctx, stop := signal.NotifyContext(t.Context(), os.Interrupt)
		defer stop()
		err := Sync(consoleContext{tm.NewContext(), ctx}, tm.Backing{tm.InSpec{Name: "retry-only", Value: false}})
		if errors.Is(err, errStopped) {
			os.Exit(130)
		}
		os.Exit(1)
	}
	f := stopFixture(t, 1000)
	t.Setenv("MDMAN_TEST_BREAK", "1")
	cmd := exec.Command(os.Args[0], "-test.run=^TestConsoleBreakStopsSync$")
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	f.stopRunning(cmd, 1000, func() error {
		return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid))
	})
}
