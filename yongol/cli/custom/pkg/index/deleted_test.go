package index

import (
	"database/sql"
	tm "github.com/tangine/tangine/go/pkg/tangine"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type deletedFixture struct {
	*testing.T
	source, held string
}

func newDeletedFixture(t *testing.T, files map[string]string) deletedFixture {
	t.Helper()
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	f := deletedFixture{t, t.TempDir(), t.TempDir()}
	for name, text := range files {
		f.write(name, text)
	}
	f.must(initialize(f.source))
	f.must(run("sync"))
	return f
}

func (f deletedFixture) must(err error) {
	f.Helper()
	if err != nil {
		f.Fatal(err)
	}
}

func (f deletedFixture) write(name, text string) {
	f.Helper()
	f.must(os.WriteFile(filepath.Join(f.source, name), []byte(text), 0600))
}

// drop takes a file out of the source. Holding it elsewhere keeps its inode from
// being reused, which would make the results depend on the file system.
func (f deletedFixture) drop(name string) {
	f.Helper()
	f.must(os.Rename(filepath.Join(f.source, name), filepath.Join(f.held, name)))
}

func (f deletedFixture) read(id int64) string {
	f.Helper()
	raw, err := os.ReadFile(filepath.Join("docs", copyName(id)))
	f.must(err)
	return string(raw)
}

func (f deletedFixture) absent(id int64) {
	f.Helper()
	if _, err := os.Lstat(filepath.Join("docs", copyName(id))); !os.IsNotExist(err) {
		f.Fatalf("copy %d still in docs: %v", id, err)
	}
}

func (f deletedFixture) state(id int64, want string) {
	f.Helper()
	db, err := sql.Open("sqlite", home+"/index.db")
	f.must(err)
	defer db.Close()
	var got string
	f.must(db.QueryRow("SELECT state FROM files WHERE id=?", id).Scan(&got))
	if got != want {
		f.Fatalf("state of %d is %q, want %q", id, got, want)
	}
}

// marked checks the number of notices and that the body is still there.
func (f deletedFixture) marked(id int64, notices int, body string) {
	f.Helper()
	text := f.read(id)
	if strings.Count(text, deletedNotice) != notices || !strings.HasSuffix(strings.TrimSpace(text), body) {
		f.Fatalf("want %d notices and %q:\n%s", notices, body, text)
	}
}

func (f deletedFixture) copies(want int) {
	f.Helper()
	entries, err := os.ReadDir("docs")
	f.must(err)
	if len(entries) != want {
		f.Fatalf("copies: %d, want %d", len(entries), want)
	}
}

func pruneAction(apply bool) error {
	return Prune(tm.NewContext(), tm.Backing{tm.InSpec{Name: "apply", Value: apply}})
}

func TestDeletedSourceKeepsCopy(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	want := strings.Replace(f.read(1), headerEnd, headerEnd+deletedNotice, 1)
	f.drop("a.txt")
	for range 3 {
		f.must(run("sync"))
		if got := f.read(1); got != want {
			t.Fatalf("metadata or body changed:\n%s", got)
		}
	}
	f.state(1, sourceMissing)

	f.write("c.txt", "unrelated")
	f.must(run("sync"))
	if f.read(1) != want {
		t.Fatal("unrelated file replaced the kept copy")
	}
	f.marked(3, 0, "unrelated")

	// Returning elsewhere clears the notice without a second copy.
	f.write("moved.txt", "alpha")
	f.must(run("sync"))
	f.marked(1, 0, "alpha")
	if !strings.Contains(f.read(1), "moved.txt") {
		t.Fatal(f.read(1))
	}
	f.state(1, "active")
	f.copies(3)

	// So does returning to the same path with new content.
	f.drop("moved.txt")
	f.must(run("sync"))
	f.marked(1, 1, "alpha")
	f.write("moved.txt", "alpha two")
	f.must(run("sync"))
	f.marked(1, 0, "alpha two")
	f.copies(3)
}

func TestMatchMissing(t *testing.T) {
	old := []*record{
		{id: 1, key: "inode", path: "a.txt", digest: "x", state: sourceMissing},
		{id: 2, key: "other", path: "b.txt", digest: "y", state: "active"},
	}
	// A new file may reuse the inode of a deleted one.
	now := []*record{{key: "inode", path: "new.txt", digest: "z"}}
	if used := match(old, now); len(used) != 0 || now[0].id != 0 {
		t.Fatal(used, now[0].id)
	}
	// A live document wins over a deleted one with the same content.
	old[0].digest = "y"
	now = []*record{{key: "third", path: "moved.txt", digest: "y"}}
	if used := match(old, now); len(used) != 1 || now[0].id != 2 {
		t.Fatal(used, now[0].id)
	}
}

func TestIdenticalSourcesReturnOnce(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "same", "b.txt": "same", "keep.txt": "keep"})
	f.drop("a.txt")
	f.drop("b.txt")
	f.must(run("sync"))
	f.marked(1, 1, "same")
	f.marked(2, 1, "same")
	f.write("x.txt", "same")
	f.write("y.txt", "same")
	f.must(run("sync"))
	f.marked(1, 0, "same")
	f.marked(2, 0, "same")
	f.copies(3)
}

func TestReplacedSourcePath(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	f.must(os.Rename(filepath.Join(f.source, "b.txt"), filepath.Join(f.source, "a.txt")))
	f.must(run("sync"))
	f.marked(1, 1, "alpha")
	f.marked(2, 0, "beta")
	// The live document keeps the shared path, not the deleted one.
	f.drop("a.txt")
	f.write("a.txt", "gamma")
	f.must(run("sync"))
	f.marked(1, 1, "alpha")
	f.marked(2, 0, "gamma")
	f.copies(2)
	f.must(pruneAction(true))
	f.absent(1)
	f.marked(2, 0, "gamma")
}

func TestLastLocalFileAndUnverifiedEmptySource(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha"})
	f.drop("a.txt")
	r := &record{path: filepath.Join(f.source, "a.txt"), key: "other-volume:1234"}
	if gone, err := sourceGone(f.source, r, nil); gone || err == nil {
		t.Fatal("unverified empty folder accepted")
	}
	f.must(run("sync"))
	f.marked(1, 1, "alpha")
	f.must(pruneAction(true))
	f.absent(1)
}

func TestExclusionAndRemovalAreNotDeletion(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	f.drop("a.txt")
	f.must(run("sync"))
	f.must(os.WriteFile(".kmdignore", []byte("*.txt\n"), 0600))
	f.must(run("sync"))
	f.absent(1)
	f.absent(2)
	f.state(1, "excluded")
	f.must(pruneAction(true))
	for id, notices := range map[int64]int{1: 1, 2: 0} {
		raw, err := os.ReadFile(filepath.Join(home, "inactive", copyName(id)))
		f.must(err)
		if strings.Count(string(raw), deletedNotice) != notices {
			t.Fatal(string(raw))
		}
	}
	f.must(os.WriteFile(".kmdignore", nil, 0600))
	f.must(run("sync"))
	f.marked(1, 1, "alpha")
	f.marked(2, 0, "beta")
	f.state(1, sourceMissing)
	f.must(execute("remove", f.source))
	f.absent(1)
	f.absent(2)
	f.state(1, "deleted")
	if _, err := os.Stat(filepath.Join(home, "inactive", copyName(1))); err != nil {
		t.Fatal(err)
	}
}

func TestAbsentState(t *testing.T) {
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	root := t.TempDir()
	for _, name := range []string{"present.txt", "photo.png"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ path, state, want string }{
		{filepath.Join(root, "gone.txt"), "active", sourceMissing},
		{filepath.Join(root, "present.txt"), "active", "active"},
		{filepath.Join(root, "photo.png"), "active", "excluded"},
		{filepath.Join(root, "gone.png"), "active", sourceMissing},
		{filepath.Join(root, "gone.png"), "excluded", "excluded"},
		{filepath.Join(t.TempDir(), "other.txt"), "active", "deleted"},
	} {
		got, err := absentState(&record{path: tc.path, state: tc.state}, []string{root}, nil)
		if err != nil || got != tc.want {
			t.Fatalf("%+v: %q %v", tc, got, err)
		}
	}
	offline := filepath.Join(root, "offline")
	if got, err := absentState(&record{path: filepath.Join(offline, "a.txt"), state: "active"}, []string{offline}, nil); err == nil {
		t.Fatal("offline source accepted", got)
	}
}

func TestPrune(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta", "c.txt": "gamma"})
	other := t.TempDir()
	f.must(execute("add", other))
	f.drop("a.txt")

	// Deleted after the last sync: not marked yet, so not prunable.
	f.must(pruneAction(true))
	f.marked(1, 0, "alpha")
	f.must(run("sync"))
	f.must(pruneAction(false))
	f.marked(1, 1, "alpha")
	f.state(1, sourceMissing)

	// The source may have moved to the drive that cannot be read.
	f.must(os.Rename(other, other+"-offline"))
	if pruneAction(true) == nil {
		t.Fatal("pruned with an offline source")
	}
	f.marked(1, 1, "alpha")
	f.must(os.Rename(other+"-offline", other))

	// Returned at the same path, then moved, both before any sync.
	for _, name := range []string{"a.txt", "moved.txt"} {
		f.write(name, "alpha")
		f.must(pruneAction(true))
		f.marked(1, 1, "alpha")
		f.drop(name)
	}

	// A copy without the notice is not ours to delete.
	text := f.read(1)
	file := filepath.Join("docs", copyName(1))
	f.must(os.WriteFile(file, []byte(strings.Replace(text, deletedNotice, "", 1)), 0600))
	f.must(pruneAction(true))
	f.marked(1, 0, "alpha")
	f.must(run("sync"))

	f.must(pruneAction(true))
	f.absent(1)
	f.state(1, "deleted")
	f.marked(2, 0, "beta")
	f.marked(3, 0, "gamma")
	if _, err := os.Stat(filepath.Join(f.source, "b.txt")); err != nil {
		t.Fatal(err)
	}
	f.must(pruneAction(true))
	f.must(run("sync"))
	f.copies(2)

	// A source that returns after pruning is indexed again.
	f.write("a.txt", "alpha")
	f.must(run("sync"))
	f.copies(3)
}

func TestPruneCopyRechecksSource(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	f.drop("a.txt")
	f.must(run("sync"))
	r := &record{id: 1, path: filepath.Join(f.source, "a.txt"), state: sourceMissing}
	f.write("a.txt", "alpha")
	if ok, err := pruneCopy(r, []string{f.source}, nil); ok || err != nil {
		t.Fatal(ok, err)
	}
	f.marked(1, 1, "alpha")
	f.drop("a.txt")
	if ok, err := pruneCopy(r, []string{f.source}, nil); !ok || err != nil {
		t.Fatal(ok, err)
	}
	f.absent(1)
	// The index still says missing, as after an interrupted prune.
	f.must(run("sync"))
	f.state(1, "deleted")
}
