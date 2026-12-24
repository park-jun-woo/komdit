package index

import (
	"context"
	"fmt"
	"maps"
	"os"

	pyeonjeon "github.com/tangine/pyeonjeon/go/pkg/pyeonjeon"
)

// The cause is never printed: it may contain addresses, paths or stored values.
const pyeonjeonWarning = "WARN: Pyeonjeon report unavailable; local sync is unaffected"

// pyeonjeonReporter is the part of the SDK that watch uses. Requests for the
// current state and reconnecting are handled by the SDK.
type pyeonjeonReporter interface {
	Report(outcome string, counts map[string]int64)
	Close()
}

// Tests replace startPyeonjeon so that they never open a connection.
var startPyeonjeon = func(ctx context.Context, warn func(error)) pyeonjeonReporter {
	return pyeonjeon.Start(ctx, "mdman", "watch", warn)
}

func warnPyeonjeon(error) { fmt.Fprintln(os.Stderr, pyeonjeonWarning) }

// pyeonjeonWatch remembers the last report of one watch run.
type pyeonjeonWatch struct {
	reporter pyeonjeonReporter // nil unless PYEONJEON_CLIENT_URL is set
	outcome  string            // empty until the first report
	sent     map[string]int64  // counts of the last report, converted included
}

func startPyeonjeonWatch(ctx context.Context) *pyeonjeonWatch {
	w := new(pyeonjeonWatch)
	if os.Getenv("PYEONJEON_CLIENT_URL") != "" {
		w.reporter = startPyeonjeon(ctx, warnPyeonjeon)
	}
	return w
}

func (w *pyeonjeonWatch) close() {
	if w.reporter != nil {
		w.reporter.Close()
	}
}

// report takes only a flag and a number, so the text of a sync error cannot
// reach the SDK. Without a connection it does not open the index.
//
// Every report describes the cycle that just completed and nothing older:
// converted is the number of that cycle alone and is never carried over.
func (w *pyeonjeonWatch) report(ok bool, converted int) {
	if w.reporter == nil {
		return
	}
	outcome := "success"
	if !ok {
		outcome = "failure"
	}
	sent := make(map[string]int64)
	counts, err := readPyeonjeonCounts()
	if err != nil {
		// A failure without any count replaces the earlier result, which would
		// otherwise keep looking current. A readable index always has converted,
		// so this cannot be taken for an empty index.
		warnPyeonjeon(err)
		outcome = "failure"
	} else {
		for state, n := range counts {
			sent[state] = int64(n)
		}
		sent["converted"] = int64(converted)
	}
	// converted is part of the comparison: a cycle without conversions after
	// one with conversions is a new result.
	unchanged := outcome == w.outcome && maps.Equal(sent, w.sent)
	if !verdict(reportSyncGraph, "connected", true, "unchanged", unchanged, "converted", int64(converted)) {
		return
	}
	// The SDK gets its own map; the copy stays here for the next comparison.
	w.outcome, w.sent = outcome, maps.Clone(sent)
	w.reporter.Report(outcome, sent)
}
