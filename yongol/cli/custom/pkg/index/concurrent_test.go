package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// syncElsewhere starts this test in another process, where it only runs a sync.
// It returns after the first copy, when that sync holds the index.
func (f deletedFixture) syncElsewhere() (*strings.Builder, <-chan error) {
	f.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^"+f.Name()+"$")
	cmd.Env = append(os.Environ(), "MDMAN_TEST_SYNC=1")
	output := new(strings.Builder)
	cmd.Stdout, cmd.Stderr = output, output
	f.must(cmd.Start())
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(time.Millisecond) {
		if _, err := os.Stat(filepath.Join("docs", copyName(1))); err == nil {
			return output, done
		}
		if time.Now().After(deadline) {
			f.Fatal("no document was converted")
		}
	}
}

// The one that came first goes on, whatever else is started meanwhile.
func TestRunningSyncSurvivesOthers(t *testing.T) {
	if os.Getenv("MDMAN_TEST_SYNC") == "1" {
		if err := run("sync"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	const files = 60
	f := stopFixture(t, files)
	output, done := f.syncElsewhere()
	reads, refused := 0, 0
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("the running sync ended after %d reads and %d other syncs: %v\n%s", reads, refused, err, output)
			}
			if reads == 0 || refused == 0 {
				t.Fatalf("nothing was tried: %d reads, %d syncs", reads, refused)
			}
			f.copies(files)
			f.rows(files)
			f.must(run("sync"))
			return
		default:
		}
		if err := run("status"); err != nil {
			t.Fatal("status:", err)
		}
		reads++
		if err := run("sync"); errors.Is(err, errIndexBusy) {
			refused++
		} else if err != nil {
			t.Fatal("second sync:", err)
		}
	}
}

// A query that is still open delays a commit but does not fail it.
func TestCommitWaitsForReader(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	db, err := sql.Open("sqlite", "file:"+home+"/index.db?mode=ro")
	f.must(err)
	defer db.Close()
	rows, err := db.Query("SELECT id FROM files")
	f.must(err)
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("no rows")
	}
	time.AfterFunc(300*time.Millisecond, func() { rows.Close() })
	f.write("c.txt", "gamma")
	f.must(run("sync"))
	f.copies(3)
}

// watch waits for an index in use, whether it is busy at the start or later.
func TestWatchWaitsForBusyIndex(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	f.write("b.txt", "beta")
	db, err := sql.Open("sqlite", home+"/index.db")
	f.must(err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec("BEGIN EXCLUSIVE")
	f.must(err)
	old := waitWatch
	defer func() { waitWatch = old }()
	waits := 0
	waitWatch = func(context.Context) bool {
		if waits++; waits > 1 {
			return false
		}
		f.copies(1)
		_, err := db.Exec("ROLLBACK")
		f.must(err)
		return true
	}
	f.must(watch(context.Background()))
	if waits != 2 {
		t.Fatal("cycles", waits)
	}
	f.copies(2)
}

func TestWriterRefusesWriters(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	lock, err := lockWriter(home)
	f.must(err)
	defer lock.Close()
	started := time.Now()
	for _, op := range []string{"sync", "retry", "prune-apply"} {
		if err = run(op); !errors.Is(err, errIndexBusy) {
			t.Fatal(op, err)
		}
	}
	if err = execute("add", f.held); !errors.Is(err, errIndexBusy) {
		t.Fatal("add", err)
	}
	if took := time.Since(started); took > 5*time.Second {
		t.Fatal("refused only after", took)
	}
	for _, op := range []string{"status", "list", "prune"} {
		f.must(run(op))
	}
	f.must(lock.Close())
	f.must(run("sync"))
}

// Until it commits, even a large transaction must not lock out readers.
func TestLargeTransactionLeavesIndexReadable(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	db, err := openWritable(home)
	f.must(err)
	defer db.Close()
	tx, err := db.Begin()
	f.must(err)
	defer tx.Rollback()
	for i := range 3000 {
		_, err = tx.Exec("INSERT INTO cache VALUES (?,?)", fmt.Sprint("large ", i), strings.Repeat("x", 3000))
		f.must(err)
	}
	started := time.Now()
	f.must(run("status"))
	if took := time.Since(started); took > 5*time.Second {
		t.Fatal("waited", took)
	}
	f.must(tx.Commit())
}
