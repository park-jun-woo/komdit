package index

import (
	"fmt"
	tm "github.com/toulminhq/toulmin/go/pkg/toulmin"
)

var Funcs = tm.Registry{
	"Init":         {Fn: Init, Usage: "in: {source: '[]string'}"},
	"SourceAdd":    {Fn: SourceAdd, Usage: "in: {source: string}"},
	"SourceRemove": {Fn: SourceRemove, Usage: "in: {source: string}"},
	"SourceList":   {Fn: SourceList, Usage: "in: {}"},
	"Sync":         {Fn: Sync, Usage: "in: {retry-only: bool}"},
	"Watch":        {Fn: Watch, Usage: "in: {}"},
	"Status":       {Fn: Status, Usage: "in: {}"},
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
	if retry {
		return run("retry")
	}
	return run("sync")
}
func Watch(c tm.Context, _ tm.Backing) error { return watch(c) }
func Status(tm.Context, tm.Backing) error    { return run("status") }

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
