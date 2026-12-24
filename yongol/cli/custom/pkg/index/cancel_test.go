package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func stopFixture(t *testing.T, files int) deletedFixture {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	f := deletedFixture{t, t.TempDir(), t.TempDir()}
	for i := range files {
		f.write(fmt.Sprintf("%02d.txt", i), fmt.Sprintf("body %d", i))
	}
	f.must(initialize(f.source))
	return f
}

// syncUntil cancels when conversion number stop starts. The converter fails
// then, as one does that is ended together with the command.
func (f deletedFixture) syncUntil(stop int) (int, error) {
	f.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	db, err := sql.Open("sqlite", "file:"+home+"/index.db?_txlock=immediate")
	f.must(err)
	defer db.Close()
	calls := 0
	mode := batchMode{ctx: ctx}
	err = runSelected(db, func(path, _ string) (string, error) {
		if calls++; calls == stop {
			cancel()
			return "", errors.New("killed")
		}
		raw, err := os.ReadFile(path)
		return string(raw), err
	}, mode.syncAvailable)
	return calls, err
}

func (f deletedFixture) rows(want int) {
	f.Helper()
	db, err := sql.Open("sqlite", home+"/index.db")
	f.must(err)
	defer db.Close()
	var all, active int
	f.must(db.QueryRow("SELECT count(*),count(CASE WHEN state='active' THEN 1 END) FROM files").Scan(&all, &active))
	if all != want || active != want {
		f.Fatalf("rows %d, active %d, want %d", all, active, want)
	}
}

func TestStopKeepsFinishedDocuments(t *testing.T) {
	f := stopFixture(t, 5)
	calls, err := f.syncUntil(3)
	if !errors.Is(err, context.Canceled) || calls != 3 {
		t.Fatal(calls, err)
	}
	// The document in progress is neither saved nor recorded as failed.
	f.copies(2)
	f.rows(2)
	calls, err = f.syncUntil(0)
	if err != nil || calls != 3 {
		t.Fatal(calls, err)
	}
	f.copies(5)
	f.rows(5)
	for i := range 5 {
		f.marked(int64(i+1), 0, fmt.Sprintf("body %d", i))
	}
}

// Copies made from cached text have no checkpoint of their own.
func TestStopKeepsCachedCopiesInIndex(t *testing.T) {
	f := stopFixture(t, 1)
	f.must(run("sync"))
	f.write("01.txt", "body 0")
	f.write("02.txt", "body 0")
	f.write("03.txt", "new")
	calls, err := f.syncUntil(1)
	if !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal(calls, err)
	}
	f.copies(3)
	f.rows(3)
}

func TestCanceledCommandsStopBeforeWork(t *testing.T) {
	f := stopFixture(t, 2)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := (batchMode{ctx: ctx}).execute("sync"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f.copies(0)
	f.must(watch(ctx))
	f.copies(0)
}

// A reply from the model has no time limit, so canceling must end the wait.
func TestCancelEndsWorker(t *testing.T) {
	if os.Getenv("MDMAN_TEST_HANG") == "1" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	t.Setenv("MDMAN_TEST_HANG", "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := ocrWorker{mode: batchMode{ctx: ctx}}
	if err := w.open(exec.Command(os.Args[0], "-test.run=^TestCancelEndsWorker$")); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()
	if _, err := w.read(); err == nil {
		t.Fatal("reply from a hanging worker")
	}
	w.stop()
	if took := time.Since(started); took > 20*time.Second {
		t.Fatal("still waited", took)
	}
}

func TestCancelEndsConverter(t *testing.T) {
	if os.Getenv("MDMAN_TEST_HANG") == "1" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	t.Setenv("MDMAN_TEST_HANG", "1")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()
	cmd := endWith(exec.CommandContext(ctx, filepath.Clean(os.Args[0]), "-test.run=^TestCancelEndsConverter$"))
	if _, err := cmd.Output(); err == nil || time.Since(started) > 20*time.Second {
		t.Fatal(err, time.Since(started))
	}
}

// stopRunning starts cmd, a sync of files documents in this folder, sends the
// signal after the first copy and checks that it stopped in between.
func (f deletedFixture) stopRunning(cmd *exec.Cmd, files int, send func() error) {
	f.Helper()
	f.must(cmd.Start())
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join("docs", copyName(1))); err == nil {
			break
		}
		if time.Now().After(deadline) {
			f.Fatal("no document was converted")
		}
	}
	f.must(send())
	err := cmd.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 130 {
		f.Fatal(err)
	}
	entries, err := os.ReadDir("docs")
	f.must(err)
	if len(entries) == files {
		f.Fatal("ran to the end")
	}
	f.rows(len(entries))
}
