package index

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// replace writes a new file next to name and moves it over name, as editors do.
func (f deletedFixture) replace(name, text string) {
	f.Helper()
	f.write(name+".new", text)
	f.must(os.Rename(filepath.Join(f.source, name+".new"), filepath.Join(f.source, name)))
}

func (f deletedFixture) from(id int64, name string) {
	f.Helper()
	if !strings.Contains(f.read(id), "filename: '"+name+"'\n") {
		f.Fatalf("copy %d is not %s:\n%s", id, name, f.read(id))
	}
}

// Each replacement frees an inode that the next new file may get.
func TestReplacedFilesKeepIDs(t *testing.T) {
	names := []string{"a.txt", "b.txt", "c.txt"}
	f := newDeletedFixture(t, map[string]string{"a.txt": "a"})
	for _, name := range names[1:] {
		f.write(name, name)
		f.must(run("sync"))
	}
	for _, round := range []string{"first ", "second "} {
		for _, name := range names {
			f.replace(name, round+name)
		}
		f.must(run("sync"))
		for i, name := range names {
			f.from(int64(i+1), name)
			f.marked(int64(i+1), 0, round+name)
		}
		f.copies(3)
	}
}

func TestNewFileDoesNotTakeDeletedID(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"keep.txt": "keep", "old.txt": "old"})
	f.must(os.Remove(filepath.Join(f.source, "old.txt")))
	f.write("new.txt", "unrelated")
	f.must(run("sync"))
	f.marked(2, 1, "old")
	f.from(3, "new.txt")
	f.copies(3)
}

func TestRenamedFilesKeepIDs(t *testing.T) {
	f := newDeletedFixture(t, map[string]string{"a.txt": "alpha", "b.txt": "beta"})
	f.must(os.Rename(filepath.Join(f.source, "a.txt"), filepath.Join(f.source, "moved.txt")))
	r, err := inspect(filepath.Join(f.source, "moved.txt"))
	f.must(err)
	text := "alpha"
	if dated(r.key) {
		// With a creation time even an edited file is recognized.
		text = "alpha two"
		f.write("moved.txt", text)
	}
	f.must(run("sync"))
	f.from(1, "moved.txt")
	f.marked(1, 0, text)
	f.copies(2)
}

func TestMatchUndatedIdentity(t *testing.T) {
	old := func() []*record {
		return []*record{
			{id: 1, key: "8:10", path: "a.txt", digest: "a", state: "active"},
			{id: 2, key: "8:20", path: "b.txt", digest: "b", state: "active"},
			{id: 3, key: "8:30", path: "c.txt", digest: "c", state: "active"},
		}
	}
	for name, c := range map[string]struct {
		now  []*record
		want []int64
	}{
		"unchanged":        {[]*record{{key: "8:10:99", path: "a.txt", digest: "a"}, {key: "8:20:99", path: "b.txt", digest: "b"}}, []int64{1, 2}},
		"inodes shifted":   {[]*record{{key: "8:40:99", path: "a.txt", digest: "a2"}, {key: "8:10:99", path: "b.txt", digest: "b2"}, {key: "8:20:99", path: "c.txt", digest: "c2"}}, []int64{1, 2, 3}},
		"no creation time": {[]*record{{key: "8:40", path: "a.txt", digest: "a2"}, {key: "8:10", path: "b.txt", digest: "b2"}, {key: "8:20", path: "c.txt", digest: "c2"}}, []int64{1, 2, 3}},
		"names swapped":    {[]*record{{key: "8:20:99", path: "a.txt", digest: "b"}, {key: "8:10:99", path: "b.txt", digest: "a"}}, []int64{2, 1}},
		"moved":            {[]*record{{key: "8:10:99", path: "x.txt", digest: "a"}}, []int64{1}},
		"reused by a new":  {[]*record{{key: "8:10:99", path: "x.txt", digest: "new"}}, []int64{0}},
	} {
		match(old(), c.now)
		for i, r := range c.now {
			if r.id != c.want[i] {
				t.Errorf("%s: %s got id %d, want %d", name, r.path, r.id, c.want[i])
			}
		}
	}
	// Equal content on shifted inodes must not trade IDs.
	same := []*record{{id: 1, key: "8:10", path: "a.txt", digest: "x"}, {id: 2, key: "8:20", path: "b.txt", digest: "x"}}
	now := []*record{{key: "8:40:99", path: "a.txt", digest: "x"}, {key: "8:10:99", path: "b.txt", digest: "x"}}
	match(same, now)
	if now[0].id != 1 || now[1].id != 2 {
		t.Error("identical documents traded IDs", now[0].id, now[1].id)
	}
}
