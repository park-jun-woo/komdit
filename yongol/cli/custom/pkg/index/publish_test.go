package index

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Copies are written inside docs. A temporary file left there by a killed run
// must stay out of the index and is removed by the next run, but nothing else is.
func TestPublishedFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	names := func(dir, want string) {
		t.Helper()
		entries, err := os.ReadDir(dir)
		must(err)
		var got []string
		for _, e := range entries {
			got = append(got, e.Name())
		}
		if strings.Join(got, " ") != want {
			t.Fatalf("%s holds %q, want %q", dir, got, want)
		}
	}
	check := func(text string) {
		t.Helper()
		file := filepath.Join("docs", copyName(1))
		raw, err := os.ReadFile(file)
		must(err)
		if !strings.HasPrefix(string(raw), copyHeader(home, 1)) || !strings.HasSuffix(string(raw), text) {
			t.Fatalf("copy = %q", raw)
		}
		info, err := os.Stat(file)
		must(err)
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
			t.Fatalf("mode %o", info.Mode().Perm())
		}
		names("docs", ".tmp-1.txt .tmp-2 .tmp-note "+copyName(1))
		pending, err := filepath.Glob(home + "/pending-*")
		must(err)
		if len(pending) != 0 {
			t.Fatalf("left %q", pending)
		}
	}
	must(initialize("."))
	must(os.WriteFile("docs/.tmp-1", []byte("half"), 0600))
	must(os.WriteFile("docs/.tmp-1.txt", nil, 0600))
	must(os.WriteFile("docs/.tmp-note", nil, 0600))
	must(os.Mkdir("docs/.tmp-2", 0700))
	must(os.WriteFile("a.txt", []byte("one"), 0600))
	must(run("sync"))
	check(headerEnd + "one\n\n")
	must(os.WriteFile("a.txt", []byte("two"), 0600))
	must(run("sync"))
	check(headerEnd + "two\n\n")

	// While another command holds the index, the file may still be in use.
	must(os.WriteFile("docs/.tmp-3", []byte("half"), 0600))
	db, err := sql.Open("sqlite", "file:"+home+"/index.db?_txlock=immediate")
	must(err)
	defer db.Close()
	tx, err := db.Begin()
	must(err)
	if run("sync") == nil {
		t.Fatal("ignored the lock")
	}
	must(tx.Rollback())
	if _, err = os.Stat("docs/.tmp-3"); err != nil {
		t.Fatal(err)
	}
	must(os.Remove("a.txt"))
	must(run("sync"))
	check(headerEnd + deletedNotice + "two\n\n")
}
