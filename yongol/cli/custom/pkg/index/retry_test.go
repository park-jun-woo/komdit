package index

import (
	"database/sql"
	"os"
	"testing"
)

func TestRetryOnly(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_OCR_MODEL", "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(run("init"))
	db, e := sql.Open("sqlite", home+"/index.db")
	must(e)
	defer db.Close()
	for i, name := range []string{"failed.txt", "warning.txt", "normal.txt", "changed.txt", "missing.txt", "photo.jpg", "new.txt", "empty.txt"} {
		must(os.WriteFile(name, []byte(name), 0600))
		if name == "new.txt" {
			continue
		}
		rec, e := inspect(name)
		must(e)
		state, reason := "failed", "error"
		switch name {
		case "warning.txt":
			state, reason = "active", "WARN: fallback"
		case "normal.txt":
			state, reason = "active", ""
		case "empty.txt":
			state, reason = "empty", ""
		case "changed.txt":
			must(os.WriteFile(name, []byte("new"), 0600))
		case "missing.txt":
			must(os.Rename(name, "moved.txt"))
		}
		_, e = db.Exec("INSERT INTO files VALUES(?,?,?,?,?,?)", i+1, name, rec.key, rec.digest, state, reason)
		must(e)
	}
	must(os.WriteFile("docs/000003.md", []byte("preserve"), 0600))
	calls := 0
	fn := func(path, engine string) (string, error) {
		if path != "failed.txt" && path != "warning.txt" {
			t.Fatal(path)
		}
		calls++
		return "converted " + path, nil
	}
	if runSelected(db, fn, batchMode{}.retryOnly) == nil {
		t.Fatal("expected skipped files")
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	for i, want := range []string{"recovered", "recovered", "active", "failed", "failed", "failed", "empty"} {
		var got string
		must(db.QueryRow("SELECT state FROM files ORDER BY id LIMIT 1 OFFSET ?", i).Scan(&got))
		if got != want {
			t.Fatal(i, got)
		}
	}
	raw, e := os.ReadFile("docs/000003.md")
	must(e)
	if string(raw) != "preserve" {
		t.Fatal("normal copy changed")
	}
	var count int
	must(db.QueryRow("SELECT count(*) FROM files").Scan(&count))
	if count != 7 {
		t.Fatal(count)
	}
	_, e = db.Exec("UPDATE files SET state='empty',reason='' WHERE state='failed'")
	must(e)
	must(runSelected(db, fn, batchMode{}.retryOnly))
	if calls != 2 {
		t.Fatal("unexpected retry")
	}
}
