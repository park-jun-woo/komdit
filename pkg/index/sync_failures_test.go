package index

import (
	"database/sql"
	"errors"
	"os"
	"testing"
)

func TestSyncFailureLifetime(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_PADDLE_MODEL", "")
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", home+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, file := range []string{"a.docx", "b.DOCX"} {
		if err := os.WriteFile(file, []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	calls := map[string]int{}
	for i, want := range []int{2, 0} {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		n, err := syncFiles(tx, func(path, engine string) (string, error) {
			calls[engine]++
			if i > 0 {
				return "recovered", nil
			}
			if engine == "markitdown" {
				return " ", nil
			}
			return "", errors.New("transient")
		})
		if err != nil || n != want {
			tx.Rollback()
			t.Fatalf("failed %d, want %d: %v", n, want, err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if calls["markitdown"] != 2 || calls["go-fast"] != 1 {
		t.Fatal(calls)
	}
}

func TestFailureWindow(t *testing.T) {
	f := make(syncFailures)
	calls := 0
	fn := func(string, string) (string, error) { calls++; return "", errors.New("transient") }
	a := &record{path: "one.png", digest: "1"}
	b := &record{path: "two.png", digest: "2"}
	c := &record{path: "copy.PNG", digest: "1"}
	rows := []*record{b, c, b}
	f.wrap(a, 3, fn)(a.path, paddle)
	f.wrap(c, 3, fn)(c.path, paddle)
	if calls != 1 || len(f.window(rows, 3)) != 1 || len(f.window(rows, 0)) != 3 {
		t.Fatal(calls)
	}
	f.wrap(c, 0, fn)(c.path, paddle)
	f.wrap(c, 3, fn)(c.path, "other")
	if calls != 3 {
		t.Fatal(calls)
	}
	body, err := f.wrap(b, 3, func(string, string) (string, error) { return "", nil })(b.path, paddle)
	if err != nil || body != "" || len(f) != 3 {
		t.Fatal(f)
	}
}

func TestFailureCopiesAndMissingPath(t *testing.T) {
	f := make(syncFailures)
	r := &record{path: "one.pdf", digest: "1"}
	calls := 0
	fn := func(path, engine string) (string, error) {
		calls++
		if calls == 1 {
			return "", &os.PathError{Op: "open", Path: path, Err: os.ErrNotExist}
		}
		return "![image](link.png)", nil
	}
	for _, name := range []string{"one.pdf", "two.pdf", "three.pdf"} {
		r.path = name
		_, err := f.wrap(r, 3, fn)(name, "markitdown")
		if name != "one.pdf" && !errors.Is(err, errOnlyImages) {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
