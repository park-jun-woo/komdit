package index

import (
	tm "github.com/toulminhq/toulmin/go/pkg/toulmin"
)

var Funcs = tm.Registry{
	"Init":   {Fn: Init, Usage: "in: {source: string}"},
	"Sync":   {Fn: Sync, Usage: "in: {}"},
	"Watch":  {Fn: Watch, Usage: "in: {}"},
	"Status": {Fn: Status, Usage: "in: {}"},
}

func Init(c tm.Context, b tm.Backing) error {
	source, err := tm.Arg[string](c, b, "source")
	if err != nil {
		return err
	}
	return initialize(source)
}
func Sync(tm.Context, tm.Backing) error      { return run("sync") }
func Watch(c tm.Context, _ tm.Backing) error { return watch(c) }
func Status(tm.Context, tm.Backing) error    { return run("status") }
