package index

import (
	tm "github.com/toulminhq/toulmin/go/pkg/toulmin"
)

var Funcs = tm.Registry{
	"Init":   {Fn: Init, Usage: "in: {}"},
	"Sync":   {Fn: Sync, Usage: "in: {}"},
	"Watch":  {Fn: Watch, Usage: "in: {}"},
	"Status": {Fn: Status, Usage: "in: {}"},
}

func Init(tm.Context, tm.Backing) error      { return run("init") }
func Sync(tm.Context, tm.Backing) error      { return run("sync") }
func Watch(c tm.Context, _ tm.Backing) error { return watch(c) }
func Status(tm.Context, tm.Backing) error    { return run("status") }
