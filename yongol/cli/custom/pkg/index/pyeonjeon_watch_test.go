package index

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// No test in this package may connect to the Pyeonjeon server of the caller.
func init() { os.Unsetenv("PYEONJEON_CLIENT_URL") }

type pyeonjeonSent struct {
	outcome string
	counts  map[string]int64
}

type fakePyeonjeon struct {
	starts, closes int
	sent           []pyeonjeonSent
	failure        error // passed to warn on start and on every report
	warn           func(error)
	onClose        func()
}

func (f *fakePyeonjeon) Report(outcome string, counts map[string]int64) {
	f.sent = append(f.sent, pyeonjeonSent{outcome, maps.Clone(counts)})
	clear(counts) // The SDK owns the map; changing it must not affect watch.
	if f.failure != nil {
		f.warn(f.failure)
	}
}

func (f *fakePyeonjeon) Close() {
	f.closes++
	if f.onClose != nil {
		f.onClose()
	}
}

func (f *fakePyeonjeon) expect(t *testing.T, n int, outcome string, counts map[string]int64) {
	t.Helper()
	if len(f.sent) != n {
		t.Fatalf("reports=%d want %d: %v", len(f.sent), n, f.sent)
	}
	if last := f.sent[n-1]; last.outcome != outcome || !maps.Equal(last.counts, counts) {
		t.Fatalf("got %v, want %s %v", last, outcome, counts)
	}
}

func useFakePyeonjeon(t *testing.T) *fakePyeonjeon {
	t.Helper()
	f := new(fakePyeonjeon)
	original := startPyeonjeon
	t.Cleanup(func() { startPyeonjeon = original })
	startPyeonjeon = func(_ context.Context, warn func(error)) pyeonjeonReporter {
		f.starts++
		f.warn = warn
		if f.failure != nil {
			warn(f.failure)
		}
		return f
	}
	return f
}

// pyeonjeonWorkspace initializes an index in a new working folder and returns its
// source folder.
func pyeonjeonWorkspace(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	source := t.TempDir()
	if err := initialize(source); err != nil {
		t.Fatal(err)
	}
	return source
}

func pyeonjeonFile(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
}

// watchOnce runs a single cycle.
func watchOnce() error {
	wait := waitWatch
	defer func() { waitWatch = wait }()
	waitWatch = func(context.Context) bool { return false }
	return watch(context.Background())
}

func pyeonjeonStderr(t *testing.T, fn func()) string {
	t.Helper()
	out, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	stderr := os.Stderr
	os.Stderr = out
	defer func() { os.Stderr = stderr }()
	fn()
	raw, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestPyeonjeonWatchOptIn(t *testing.T) {
	source := pyeonjeonWorkspace(t)
	pyeonjeonFile(t, source, "a.txt", "body")
	fake := useFakePyeonjeon(t)
	check := func() {
		t.Helper()
		if err := watchOnce(); err != nil {
			t.Fatal(err)
		}
		if fake.starts != 0 || fake.closes != 0 || len(fake.sent) != 0 {
			t.Fatalf("SDK used without an address: %+v", fake)
		}
	}
	check()
	t.Setenv("PYEONJEON_CLIENT_URL", "")
	check()
	if _, err := os.Stat("docs/000001.md"); err != nil {
		t.Fatal("local sync did not run:", err)
	}

	// Reading counts here would fail and warn, so silence means no access.
	t.Chdir(t.TempDir())
	if text := pyeonjeonStderr(t, func() { startPyeonjeonWatch(context.Background()).report(true, 1) }); text != "" {
		t.Fatalf("index opened without an address: %q", text)
	}
}

func TestPyeonjeonManualCommandsStayLocal(t *testing.T) {
	source := pyeonjeonWorkspace(t)
	pyeonjeonFile(t, source, "a.txt", "body")
	t.Setenv("PYEONJEON_CLIENT_URL", "ws://127.0.0.1:1/ws")
	fake := useFakePyeonjeon(t)
	for _, op := range []string{"sync", "retry", "status", "list"} {
		if err := run(op); err != nil {
			t.Fatal(op, err)
		}
	}
	// A second watch is refused before it connects.
	lock, err := lockWatch(home)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err = watchOnce(); !errors.Is(err, errWatchRunning) {
		t.Fatal(err)
	}
	if fake.starts != 0 || len(fake.sent) != 0 {
		t.Fatalf("SDK used: %+v", fake)
	}
}

func TestPyeonjeonWatchReportsCycle(t *testing.T) {
	source := pyeonjeonWorkspace(t)
	pyeonjeonFile(t, source, "secret-name.txt", "secret-body")
	t.Setenv("PYEONJEON_CLIENT_URL", "ws://127.0.0.1:1/ws")
	fake := useFakePyeonjeon(t)
	fake.failure = errors.New("secret-cause")
	fake.onClose = func() {
		if lock, err := lockWatch(home); !errors.Is(err, errWatchRunning) {
			if err == nil {
				lock.Close()
			}
			t.Error("lock released before the SDK was closed:", err)
		}
	}
	cycle := func() {
		t.Helper()
		var err error
		text := pyeonjeonStderr(t, func() { err = watchOnce() })
		if err != nil {
			t.Fatal(err)
		}
		// One warning on start and one on report, both without the cause.
		if strings.Count(text, pyeonjeonWarning+"\n") != 2 || strings.Contains(text, "secret-cause") {
			t.Fatal(text)
		}
	}

	cycle()
	fake.expect(t, 1, "success", map[string]int64{"active": 1, "converted": 1})
	if _, err := os.Stat("docs/000001.md"); err != nil {
		t.Fatal(err)
	}
	// A new watch always sends its first state.
	cycle()
	fake.expect(t, 2, "success", map[string]int64{"active": 1, "converted": 0})

	// A PDF named .docx fails without starting a converter.
	pyeonjeonFile(t, source, "secret-bad.docx", "%PDF-1.7 secret-body")
	cycle()
	fake.expect(t, 3, "failure", map[string]int64{"active": 1, "failed": 1, "converted": 0})
	if fake.starts != 3 || fake.closes != 3 {
		t.Fatalf("starts=%d closes=%d", fake.starts, fake.closes)
	}
}

func TestPyeonjeonWatchSkipsDuplicates(t *testing.T) {
	t.Chdir(t.TempDir())
	pyeonjeonIndex(t, home, "active", "active", "secret-state")
	fake := new(fakePyeonjeon)
	w := pyeonjeonWatch{reporter: fake}
	for i, step := range []struct {
		ok        bool
		converted int
		reports   int
	}{
		{true, 0, 1},  // first
		{true, 0, 1},  // same
		{true, 2, 2},  // same counts, new conversions
		{true, 2, 3},  // new conversions are always reported
		{true, 0, 4},  // no conversions any more: 2 must not stay the latest
		{true, 0, 4},  // same again
		{false, 0, 5}, // outcome changed
		{false, 0, 5},
		{true, 0, 6},
	} {
		w.report(step.ok, step.converted)
		if len(fake.sent) != step.reports {
			t.Fatalf("step %d: reports=%d want %d", i, len(fake.sent), step.reports)
		}
		outcome := "failure"
		if step.ok {
			outcome = "success"
		}
		// A skipped step leaves the previous report, whose number may differ.
		last := fake.sent[len(fake.sent)-1]
		if last.outcome != outcome || last.counts["active"] != 2 || len(last.counts) != 2 {
			t.Fatalf("step %d: %v", i, last)
		}
	}
	// Each report carries the conversions of its own cycle only.
	for i, want := range []int64{0, 2, 2, 0, 0, 0} {
		if n := fake.sent[i].counts["converted"]; n != want {
			t.Fatalf("report %d: converted=%d want %d", i, n, want)
		}
	}
	fake.expect(t, 6, "success", map[string]int64{"active": 2, "converted": 0})

	db, err := sql.Open("sqlite", home+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec("UPDATE files SET state='missing' WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	w.report(true, 0)
	fake.expect(t, 7, "success", map[string]int64{"active": 1, "missing": 1, "converted": 0})
}

func TestPyeonjeonWatchUnreadableIndex(t *testing.T) {
	t.Chdir(t.TempDir())
	pyeonjeonIndex(t, home, "active")
	fake := new(fakePyeonjeon)
	w := pyeonjeonWatch{reporter: fake}
	w.report(true, 0)

	if err := os.Rename(home+"/index.db", home+"/moved.db"); err != nil {
		t.Fatal(err)
	}
	// The earlier success must not stay the latest result: a failure without
	// any count, not even converted, replaces it.
	if text := pyeonjeonStderr(t, func() { w.report(true, 3) }); text != pyeonjeonWarning+"\n" {
		t.Fatalf("%q", text)
	}
	fake.expect(t, 2, "failure", map[string]int64{})

	// The same unreadable state is warned about again but not sent twice.
	if text := pyeonjeonStderr(t, func() { w.report(false, 0) }); text != pyeonjeonWarning+"\n" {
		t.Fatalf("%q", text)
	}
	fake.expect(t, 2, "failure", map[string]int64{})

	// Conversions of the unreadable cycle are not carried over.
	if err := os.Rename(home+"/moved.db", home+"/index.db"); err != nil {
		t.Fatal(err)
	}
	w.report(true, 0)
	fake.expect(t, 3, "success", map[string]int64{"active": 1, "converted": 0})

	// A failed sync over a readable empty index still has converted.
	t.Chdir(t.TempDir())
	pyeonjeonIndex(t, home)
	w.report(false, 0)
	fake.expect(t, 4, "failure", map[string]int64{"converted": 0})
}
