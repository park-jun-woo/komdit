package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestOCRDeadline(t *testing.T) {
	if os.Getenv("KOMDIT_TEST_SLEEP") == "1" {
		time.Sleep(time.Minute)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestOCRDeadline$")
	cmd.Env = append(os.Environ(), "KOMDIT_TEST_SLEEP=1")
	out, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	w := ocrWorker{cmd: cmd, output: json.NewDecoder(out)}
	defer cmd.Wait()
	if _, e = w.read(100 * time.Millisecond); !errors.Is(e, context.DeadlineExceeded) {
		t.Fatal(e)
	}
}

func TestResumeAfterCheckpoint(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KOMDIT_PADDLE_MODEL", "")
	if err := run("init"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 51; i++ {
		if err := os.WriteFile(fmt.Sprintf("%02d.txt", i), []byte(fmt.Sprint(i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	db, e := sql.Open("sqlite", home+"/index.db")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	stop := errors.New("interrupted")
	_, _, e = syncAvailable(tx, convert, func() (*sql.Tx, error) {
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return nil, stop
	})
	if !errors.Is(e, stop) {
		t.Fatal(e)
	}
	tx, e = db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	calls := 0
	n, e := syncFiles(tx, func(p, k string) (string, error) { calls++; return convert(p, k) })
	if e != nil || n != 0 || calls != 1 {
		t.Fatalf("failures=%d calls=%d err=%v", n, calls, e)
	}
}

func TestMinOCRLines(t *testing.T) {
	for raw, want := range map[string]int{"": 3, "0": 0, "4": 4, "-1": -1, "bad": -1} {
		t.Setenv("KOMDIT_OCR_MIN_LINES", raw)
		got, err := minOCRLines()
		if (err != nil) != (want < 0) || err == nil && got != want {
			t.Fatalf("%q: %d %v", raw, got, err)
		}
	}
}

func TestImageCacheByMinimum(t *testing.T) {
	t.Setenv("KOMDIT_PADDLE_MODEL", "test")
	path := t.TempDir() + "/test.jpg"
	if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := inspect(path)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err = tx.Exec("CREATE TABLE cache(key TEXT PRIMARY KEY,body TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		lines int
		fresh bool
		text  string
	}{{3, true, ""}, {0, true, "ok"}, {3, false, ""}, {4, true, ""}, {0, false, "ok"}} {
		body, fresh, e := loadBody(tx, r, func(string, string) (string, error) { return tc.text, nil }, true, tc.lines)
		if e != nil || fresh != tc.fresh || body != tc.text {
			t.Fatalf("%d: %v %q %v", tc.lines, fresh, body, e)
		}
	}
}
