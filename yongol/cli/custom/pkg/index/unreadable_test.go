package index

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const journal = home + "/index.db-journal"

// interrupt moves the test to a copy of the workspace as a command leaves it
// that ends while it is writing to the index.
func interrupt(t *testing.T) {
	t.Helper()
	db, err := sql.Open("sqlite", home+"/index.db?_pragma=cache_size(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := range 50 {
		if _, err = tx.Exec("INSERT INTO cache VALUES (?,?)", fmt.Sprint("unfinished ", i), strings.Repeat("x", 3000)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec("UPDATE files SET state='failed'"); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err = os.CopyFS(other, os.DirFS(".")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(other)
	if info, err := os.Stat(journal); err != nil || info.Size() == 0 {
		t.Fatal("no journal to test with", err)
	}
}

// damage overwrites the start of a file with zeros.
func damage(t *testing.T, name string) {
	t.Helper()
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err = f.Write(make([]byte, 512)); err != nil {
		t.Fatal(err)
	}
}

func unchangedBy(t *testing.T, name string, do func()) {
	t.Helper()
	before := workspaceFiles(t)
	do()
	if !maps.Equal(before, workspaceFiles(t)) {
		t.Fatal(name, "changed the workspace")
	}
}

// An index in the middle of a write of the other system is not taken for ours,
// even if its first page is not there yet.
func TestUnreadableForeignIndex(t *testing.T) {
	for _, recorded := range []bool{true, false} {
		foreignWorkspace(t, "", recorded)
		interrupt(t)
		damage(t, home+"/index.db")
		for _, op := range []string{"sync", "retry", "prune", "prune-apply"} {
			unchangedBy(t, op, func() { wantForeign(t, op, run(op)) })
		}
		unchangedBy(t, "watch", func() { wantForeign(t, "watch", watch(context.Background())) })
		for _, op := range []string{"status", "list"} {
			unchangedBy(t, op, func() { _ = run(op) })
		}
	}
}

// Without a usable journal nothing tells whose index it is.
func TestUnreadableIndexIsNotOpened(t *testing.T) {
	newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	interrupt(t)
	damage(t, home+"/index.db")
	damage(t, journal)
	refused := func(op string, err error) {
		t.Helper()
		if err == nil {
			t.Fatal(op, "accepted")
		}
		if op != "status" && op != "list" && !strings.Contains(err.Error(), "nothing was changed") {
			t.Fatal(op, err)
		}
	}
	for _, op := range []string{"sync", "retry", "prune", "prune-apply", "status", "list"} {
		unchangedBy(t, op, func() { refused(op, run(op)) })
	}
	unchangedBy(t, "watch", func() { refused("watch", watch(context.Background())) })
}

// Commands that only show something leave the journal of our own index to the
// next sync, which continues from the last commit.
func TestInterruptedIndexIsRestoredBySync(t *testing.T) {
	for name, torn := range map[string]bool{"journal": false, "journal and torn index": true} {
		t.Run(name, func(t *testing.T) {
			f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
			interrupt(t)
			if torn {
				damage(t, home+"/index.db")
			}
			before := f.read(1) + f.read(2)
			for _, op := range []string{"status", "list", "prune"} {
				unchangedBy(t, op, func() {
					if err := run(op); err != nil && !torn {
						t.Fatal(op, err)
					}
				})
			}
			f.must(run("sync"))
			if _, err := os.Stat(filepath.FromSlash(journal)); !os.IsNotExist(err) {
				t.Fatal("journal left", err)
			}
			f.rows(2)
			f.state(1, "active")
			if f.read(1)+f.read(2) != before {
				t.Fatal("copies changed")
			}
		})
	}
}
