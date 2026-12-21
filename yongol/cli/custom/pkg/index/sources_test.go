package index

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMultiSource(t *testing.T) {
	base := t.TempDir()
	t.Chdir(t.TempDir())
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	dirs := []string{}
	for _, n := range []string{"계약", "계약서", "정산"} {
		p := filepath.Join(base, n)
		must(os.Mkdir(p, 0700))
		dirs = append(dirs, p)
	}
	a, b, c := dirs[0], dirs[1], dirs[2]
	write := func(p, text string) { must(os.WriteFile(p, []byte(text), 0600)) }
	check := func(p, text string) {
		t.Helper()
		v, e := os.ReadFile(p)
		must(e)
		if !strings.Contains(string(v), text) {
			t.Fatalf("missing %s in %s", text, p)
		}
	}
	first := filepath.Join(a, "same.txt")
	second := filepath.Join(b, "same.txt")
	write(first, "alpha")
	write(second, "beta")
	must(initialize(a, b))
	must(run("sync"))
	check("docs/000001.md", "alpha")
	check("docs/000002.md", "beta")
	for _, root := range []string{a, base, "docs", home} {
		if execute("add", root) == nil {
			t.Fatalf("accepted overlap %q", root)
		}
	}
	must(execute("add", c))
	moved := filepath.Join(c, "moved.txt")
	must(os.Rename(first, moved))
	must(run("sync"))
	check("docs/000001.md", "moved.txt")
	must(os.Rename(c, c+"-offline"))
	write(second, "gamma")
	if run("sync") == nil {
		t.Fatal("expected partial error")
	}
	check("docs/000001.md", "alpha")
	check("docs/000002.md", "gamma")
	must(execute("remove", c))
	check(".komdit/inactive/000001.md", "alpha")
	check(filepath.Join(c+"-offline", "moved.txt"), "alpha")
	must(execute("remove", a))
	must(run("sync"))
	check("docs/000002.md", "gamma")
	must(execute("remove", b))
	check(second, "gamma")
	write("ignored.txt", "not indexed")
	must(run("sync"))
	entries, e := os.ReadDir("docs")
	must(e)
	if len(entries) > 0 {
		t.Fatal("empty source list was ignored")
	}
	if execute("remove", b) == nil {
		t.Fatal("removed unknown folder")
	}
	must(execute("add", b))
	must(run("sync"))
	entries, e = os.ReadDir("docs")
	must(e)
	if len(entries) != 1 {
		t.Fatal("re-add failed")
	}
}

func TestLegacyMultiSource(t *testing.T) {
	root := t.TempDir()
	t.Chdir(t.TempDir())
	if e := run("init"); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", home+"/index.db")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	if _, e = db.Exec("DROP TABLE source"); e != nil {
		t.Fatal(e)
	}
	if e = execute("add", root); e != nil {
		t.Fatal(e)
	}
	roots, e := readSources(db)
	if e != nil || len(roots) != 2 || roots[0] != "." {
		t.Fatal(roots, e)
	}
}
