package index

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceIgnore(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_OCR_MODEL", "")
	t.Setenv("KOMDIT_IMAGE_MODEL", "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, b := t.TempDir(), t.TempDir()
	must(initialize(a, b))
	db, err := sql.Open("sqlite", home+"/index.db")
	must(err)
	defer db.Close()
	first := filepath.Join(a, "A.TXT")
	must(os.WriteFile(first, []byte("one"), 0600))
	calls := 0
	convertTest := func(path, engine string) (string, error) { calls++; return path, nil }
	must(runSelected(db, convertTest, batchMode{}.syncAvailable))
	must(os.Mkdir(filepath.Join(b, "private"), 0700))
	for _, f := range []string{"private/keep.txt", "keep.txt", "ignore.xlsx"} {
		must(os.WriteFile(filepath.Join(b, f), []byte(f), 0600))
	}
	must(os.WriteFile(".kmdignore", []byte("\uFEFF*.txt\r\n!keep.txt\r\nprivate/\n*.xlsx\n"), 0600))
	_, err = db.Exec("UPDATE files SET reason='warn' WHERE id=1")
	must(err)
	must(runSelected(db, convertTest, batchMode{}.retryOnly))
	var reason string
	must(db.QueryRow("SELECT reason FROM files WHERE id=1").Scan(&reason))
	if reason != "warn" {
		t.Fatal("ignored file was retried")
	}
	must(runSelected(db, convertTest, batchMode{}.syncAvailable))
	if calls != 2 {
		t.Fatalf("conversions %d", calls)
	}
	if _, err = os.Stat("docs/000001.md"); !os.IsNotExist(err) {
		t.Fatal("still searchable")
	}
	_, err = os.Stat(".komdit/inactive/000001.md")
	must(err)
	_, err = os.Stat(first)
	must(err)
	must(os.WriteFile(".kmdignore", []byte("private/\n*.xlsx\n"), 0600))
	must(runSelected(db, convertTest, batchMode{}.syncAvailable))
	_, err = os.Stat("docs/000001.md")
	must(err)
	if calls != 2 {
		t.Fatal("cache not reused")
	}
}
