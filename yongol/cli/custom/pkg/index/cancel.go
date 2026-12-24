package index

import (
	"context"
	"fmt"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	tm "github.com/tangine/tangine/go/pkg/tangine"
)

// errStopped wraps context.Canceled, which the command line turns into the
// exit code for a canceled command.
var errStopped = fmt.Errorf("stopped; finished documents are saved. Run mdman sync again to continue: %w", context.Canceled)

// stoppable returns the context of a command. The entry point cancels it on
// Ctrl+C and Ctrl+Break; SIGTERM, which Go also raises when a Windows console
// is closed, takes the same way.
func stoppable(c tm.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(tm.GoContext(c), syscall.SIGTERM)
}

func (mode batchMode) context() context.Context {
	if mode.ctx == nil {
		return context.Background()
	}
	return mode.ctx
}

// stopped is checked between documents, where the index and docs agree.
func (mode batchMode) stopped() error {
	if mode.context().Err() != nil {
		return errStopped
	}
	return nil
}

// endWith makes a canceled command end cmd together with its children. On
// Windows a script such as markitdown.exe only launches the real process.
func endWith(cmd *exec.Cmd) *exec.Cmd {
	cmd.Cancel = func() error {
		killOCR(cmd)
		return nil
	}
	return cmd
}

// waitWatch pauses between two cycles and reports whether to go on. Tests
// replace it to run a single cycle.
var waitWatch = func(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(30 * time.Second):
		return true
	}
}
