package index

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	service "github.com/tangine/tangstd/go/pkg/errors"
)

// otherForm is what the other operating system would have stored.
type otherForm struct{ os, root, separator, identity string }

func foreignForm() otherForm {
	if runtime.GOOS == "windows" {
		return otherForm{"linux", "/home/user/원본 자료", "/", "2096:38670696"}
	}
	return otherForm{"windows", `C:\Users\user\원본 자료`, `\`, "519361270:4194304:272793:1798090243704751500"}
}

func indexExec(t *testing.T, query string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", home+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// foreignWorkspace makes an index of two documents look like one written on
// the other operating system. An empty root stands for the working folder.
func foreignWorkspace(t *testing.T, root string, recorded bool) deletedFixture {
	t.Helper()
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	other := foreignForm()
	prefix, stored := root+other.separator, root
	if root == "" {
		prefix, stored = "하위"+other.separator, "."
	}
	indexExec(t, "UPDATE source SET root=?", stored)
	indexExec(t, "UPDATE files SET path=? || CASE id WHEN 1 THEN 'a.txt' ELSE 'b.txt' END, identity=?", prefix, other.identity)
	if recorded {
		indexExec(t, "UPDATE workspace SET os=?", other.os)
	} else {
		indexExec(t, "DROP TABLE workspace")
	}
	return f
}

func workspaceFiles(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			files[p] = "folder"
			return nil
		}
		raw, err := os.ReadFile(p)
		files[p] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func wantForeign(t *testing.T, name string, err error) {
	t.Helper()
	var refused *service.ServiceError
	if !errors.As(err, &refused) || refused.Status != 501 || !strings.Contains(err.Error(), "nothing was changed") {
		t.Fatalf("%s: %v", name, err)
	}
}

func TestForeignWorkspace(t *testing.T) {
	root := foreignForm().root
	for name, c := range map[string]struct {
		root     string
		recorded bool
	}{
		"absolute":           {root, false},
		"absolute, recorded": {root, true},
		"working folder":     {"", false},
		"no trace, recorded": {"", true},
	} {
		t.Run(name, func(t *testing.T) {
			foreignWorkspace(t, c.root, c.recorded)
			if name == "no trace, recorded" {
				indexExec(t, "DELETE FROM files")
			}
			before := workspaceFiles(t)
			for _, op := range []string{"sync", "retry", "prune", "prune-apply"} {
				wantForeign(t, op, run(op))
			}
			wantForeign(t, "add", execute("add", t.TempDir()))
			wantForeign(t, "remove", execute("remove", root))
			wantForeign(t, "install", installWatch())
			wantForeign(t, "watch", watch(context.Background()))
			// What was recorded can still be shown.
			for _, op := range []string{"status", "list"} {
				if err := run(op); err != nil {
					t.Fatal(op, err)
				}
			}
			if !maps.Equal(before, workspaceFiles(t)) {
				t.Fatal("workspace of another system changed")
			}
		})
	}
}

// A journal without a visible lock may belong to a sync that is running on the
// other system. Rolling it back would destroy that index.
func TestForeignWorkspaceJournal(t *testing.T) {
	foreignWorkspace(t, foreignForm().root, false)
	db, err := sql.Open("sqlite", home+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("UPDATE files SET reason='running'"); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	if err = os.CopyFS(other, os.DirFS(".")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(other)
	before := workspaceFiles(t)
	if before[filepath.Join(home, "index.db-journal")] == "" {
		t.Fatal("no journal to test with")
	}
	wantForeign(t, "sync", run("sync"))
	if err = run("status"); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(before, workspaceFiles(t)) {
		t.Fatal("journal of another system changed")
	}
}

// Indexes made before the owner was recorded continue without any change.
func TestUnrecordedWorkspaceContinues(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	indexExec(t, "DROP TABLE workspace")
	before := f.read(1) + f.read(2)
	f.must(run("status"))
	origin, err := readOrigin(home)
	if err != nil || origin.recorded != "" || origin.foreign {
		t.Fatal(origin, err)
	}
	f.must(run("sync"))
	origin, err = readOrigin(home)
	if err != nil || origin.recorded != runtime.GOOS || origin.foreign {
		t.Fatal(origin, err)
	}
	if f.read(1)+f.read(2) != before {
		t.Fatal("copies changed")
	}
	// Rows left by the other system do not lock the owner out.
	indexExec(t, "DROP TABLE workspace")
	indexExec(t, "UPDATE files SET identity=?,state='deleted' WHERE id=2", foreignForm().identity)
	f.must(run("sync"))
	f.state(1, "active")
	if f.read(1) != before[:len(f.read(1))] {
		t.Fatal("copy changed")
	}
}

// Even without the check above, a source that cannot be reached here is
// offline, not deleted.
func TestForeignSourceIsOffline(t *testing.T) {
	f := foreignWorkspace(t, foreignForm().root, false)
	indexExec(t, workspaceSchema)
	indexExec(t, "INSERT INTO workspace VALUES (?)", runtime.GOOS)
	kept := func(name string) {
		t.Helper()
		if err := run("sync"); err == nil {
			t.Fatal(name, "accepted")
		}
		f.marked(1, 0, "alpha")
		f.marked(2, 0, "beta")
		f.state(1, "active")
		f.state(2, "active")
	}
	kept("offline source")
	indexExec(t, "UPDATE source SET root=?", f.held)
	kept("unknown source")
}

// What an older version left behind when it synced on the other system.
func TestTracesOfBothSystems(t *testing.T) {
	other := foreignForm()
	for name, c := range map[string]struct {
		root    string // added to the working folder
		change  string
		foreign bool
		says    string
	}{
		"last sync elsewhere":           {"", "UPDATE files SET identity=?", true, "was last synced on"},
		"interrupted there":             {"", "UPDATE files SET identity=? WHERE id=1", true, "partly on"},
		"synced here again, one failed": {"", "UPDATE files SET identity=?,state='failed' WHERE id=1", false, ""},
		"synced here again, one gone":   {"", "UPDATE files SET identity=?,state='missing' WHERE id=1", false, ""},
		"only failed ones left":         {"", "UPDATE files SET identity=?,state='failed'", true, "was last synced on"},
		"source of this system":         {t.TempDir(), "UPDATE files SET identity=?", false, ""},
		"source of the other system":    {other.root, "SELECT ?", true, "belongs to"},
	} {
		t.Run(name, func(t *testing.T) {
			f := stopFixture(t, 0)
			f.must(execute("remove", f.source))
			f.must(execute("add", "."))
			for _, name := range []string{"a.txt", "b.txt", "c.txt"} {
				f.must(os.WriteFile(name, []byte(name), 0600))
			}
			f.must(run("sync"))
			f.rows(3)
			if c.root != "" {
				indexExec(t, "INSERT INTO source VALUES (?)", c.root)
			}
			indexExec(t, c.change, other.identity)
			indexExec(t, "DROP TABLE workspace")
			origin, err := readOrigin(home)
			f.must(err)
			if origin.foreign != c.foreign {
				t.Fatalf("%+v", origin)
			}
			if !c.foreign {
				f.must(run("sync"))
				f.copies(3)
				return
			}
			before := workspaceFiles(t)
			err = run("sync")
			wantForeign(t, "sync", err)
			if !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), "v0.2.1") != (c.root == "") {
				t.Fatal(err)
			}
			f.must(run("status"))
			if !maps.Equal(before, workspaceFiles(t)) {
				t.Fatal("workspace changed")
			}
		})
	}
}

func TestContainsForeignPath(t *testing.T) {
	for _, c := range []struct {
		parent, child string
		want          bool
	}{
		{`C:\자료`, `C:\자료\a.txt`, true},
		{`C:\자료`, `c:\자료\하위\a.txt`, true},
		{`C:\자료`, `C:\자료`, true},
		{`C:\`, `C:\a.txt`, true},
		{`\\nas\share`, `\\nas\share\a.txt`, true},
		{`C:\자료`, `C:\자료2\a.txt`, false},
		{`C:\자료`, `D:\자료\a.txt`, false},
		{`/home/user`, `/home/user/a.txt`, true},
		{`/home/user`, `/home/user2/a.txt`, false},
		{`/home/user`, `C:\home\user\a.txt`, false},
	} {
		if got := containsPath(c.parent, c.child); got != c.want {
			t.Errorf("containsPath(%q, %q) = %v", c.parent, c.child, got)
		}
	}
}

func TestIndexBusy(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	db, err := sql.Open("sqlite", "file:"+home+"/index.db?_txlock=immediate")
	f.must(err)
	defer db.Close()
	tx, err := db.Begin()
	f.must(err)
	defer tx.Rollback()
	if err = run("sync"); !errors.Is(err, errIndexBusy) || strings.Contains(err.Error(), "SQLITE") {
		t.Fatal(err)
	}
}
