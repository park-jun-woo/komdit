package index

import (
	"errors"
	"fmt"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"os"
)

var Funcs = tm.Registry{
	"Init":         {Fn: Init, Usage: "in: {source: '[]string'}"},
	"SourceAdd":    {Fn: SourceAdd, Usage: "in: {source: string}"},
	"SourceRemove": {Fn: SourceRemove, Usage: "in: {source: string}"},
	"SourceList":   {Fn: SourceList, Usage: "in: {}"},
	"Sync":         {Fn: Sync, Usage: "in: {retry-only: bool, serial: bool, parallel: int64}"},
	"Watch":        {Fn: Watch, Usage: "in: {install: bool, uninstall: bool, status: bool}"},
	"Status":       {Fn: Status, Usage: "in: {}"},
	"Prune":        {Fn: Prune, Usage: "in: {apply: bool}"},
}

func Init(c tm.Context, b tm.Backing) error {
	sources, err := tm.Arg[[]any](c, b, "source")
	if err != nil {
		return err
	}
	var roots []string
	for _, v := range sources {
		root, ok := v.(string)
		if !ok {
			return fmt.Errorf("invalid source")
		}
		roots = append(roots, root)
	}
	return initialize(roots...)
}
func Sync(c tm.Context, b tm.Backing) error {
	retry, err := tm.Arg[bool](c, b, "retry-only")
	if err != nil {
		return err
	}
	serial, err := tm.OptArg[bool](c, b, "serial")
	if err != nil {
		return err
	}
	count, specified := b.Get(c, "parallel")
	mode, err := selectBatch(serial, count, specified, probeGPU)
	if err != nil {
		return err
	}
	if specified {
		fmt.Fprintf(os.Stderr, "OCR --parallel %d\n", mode.size())
	}
	ctx, stop := stoppable(c)
	defer stop()
	mode.ctx = ctx
	if retry {
		return mode.execute("retry")
	}
	return mode.execute("sync")
}
func Watch(c tm.Context, b tm.Backing) error {
	action := func() error {
		ctx, stop := stoppable(c)
		defer stop()
		return watch(ctx)
	}
	chosen := 0
	for _, option := range []struct {
		name string
		run  func() error
	}{{"install", installWatch}, {"uninstall", uninstallWatch}, {"status", showWatch}} {
		on, err := tm.OptArg[bool](c, b, option.name)
		if err != nil {
			return err
		}
		if on {
			action = option.run
			chosen++
		}
	}
	if chosen > 1 {
		return errors.New("--install, --uninstall and --status are mutually exclusive")
	}
	return action()
}
func Status(tm.Context, tm.Backing) error { return run("status") }

// Prune only previews unless apply is set.
func Prune(c tm.Context, b tm.Backing) error {
	apply, err := tm.OptArg[bool](c, b, "apply")
	if err != nil {
		return err
	}
	if apply {
		return run("prune-apply")
	}
	return run("prune")
}

func SourceAdd(c tm.Context, b tm.Backing) error    { return changeSource(c, b, "add") }
func SourceRemove(c tm.Context, b tm.Backing) error { return changeSource(c, b, "remove") }
func SourceList(tm.Context, tm.Backing) error       { return run("list") }
func changeSource(c tm.Context, b tm.Backing, op string) error {
	src, e := tm.Arg[string](c, b, "source")
	if e != nil {
		return e
	}
	return execute(op, src)
}
