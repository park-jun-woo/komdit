package index

import (
	"context"
	"fmt"
	"maps"
	"os"

	tomun "github.com/park-jun-woo/tomun/go"
)

// The cause is never printed: it may contain addresses, paths or stored values.
const tomunWarning = "WARN: Tomun report unavailable; local sync is unaffected"

// tomunReporter is the part of the SDK that watch uses. Requests for the
// current state and reconnecting are handled by the SDK.
type tomunReporter interface {
	Report(outcome string, counts map[string]int64)
	Close()
}

// Tests replace startTomun so that they never open a connection.
var startTomun = func(ctx context.Context, warn func(error)) tomunReporter {
	return tomun.Start(ctx, "mdman", "watch", warn)
}

func warnTomun(error) { fmt.Fprintln(os.Stderr, tomunWarning) }

// tomunWatch remembers the last report of one watch run.
type tomunWatch struct {
	reporter tomunReporter    // nil unless TOMUN_CLIENT_URL is set
	outcome  string           // empty until the first report
	sent     map[string]int64 // counts of the last report, converted included
}

func startTomunWatch(ctx context.Context) *tomunWatch {
	w := new(tomunWatch)
	if os.Getenv("TOMUN_CLIENT_URL") != "" {
		w.reporter = startTomun(ctx, warnTomun)
	}
	return w
}

func (w *tomunWatch) close() {
	if w.reporter != nil {
		w.reporter.Close()
	}
}

// report takes only a flag and a number, so the text of a sync error cannot
// reach the SDK. Without a connection it does not open the index.
//
// Every report describes the cycle that just completed and nothing older:
// converted is the number of that cycle alone and is never carried over.
func (w *tomunWatch) report(ok bool, converted int) {
	if w.reporter == nil {
		return
	}
	outcome := "success"
	if !ok {
		outcome = "failure"
	}
	sent := make(map[string]int64)
	counts, err := readTomunCounts()
	if err != nil {
		// A failure without any count replaces the earlier result, which would
		// otherwise keep looking current. A readable index always has converted,
		// so this cannot be taken for an empty index.
		warnTomun(err)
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
