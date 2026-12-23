package index

import (
	"database/sql"
	"maps"
	"os"
	"path/filepath"
	"testing"
)

// tomunIndex creates dir/index.db with one document per given state.
func tomunIndex(t *testing.T, dir string, states ...any) {
	t.Helper()
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dir+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	for _, state := range states {
		if _, err = db.Exec("INSERT INTO files(path,state,reason) VALUES ('secret-path.txt',?,'secret-reason')", state); err != nil {
			t.Fatal(err)
		}
	}
}

func tomunRefused(t *testing.T, want error) {
	t.Helper()
	// Comparing the exact value also proves that no cause is attached.
	if counts, err := readTomunCounts(); err != want || counts != nil {
		t.Fatalf("counts=%v err=%v, want %v", counts, err, want)
	}
}

func TestReadTomunCounts(t *testing.T) {
	for _, dir := range []string{home, legacyHome} {
		t.Run(dir, func(t *testing.T) {
			t.Chdir(t.TempDir())
			tomunIndex(t, dir,
				"active", "active", "empty", "partial", "recovered", "failed", "failed", "failed",
				"skipped", "excluded", "missing", "deleted",
				"secret-state", "ACTIVE", "", nil)
			before, err := os.ReadFile(dir + "/index.db")
			if err != nil {
				t.Fatal(err)
			}

			out, err := os.Create(filepath.Join(t.TempDir(), "stdout"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			stdout := os.Stdout
			os.Stdout = out
			got, err := readTomunCounts()
			os.Stdout = stdout
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]int{
				"active": 2, "empty": 1, "partial": 1, "recovered": 1, "failed": 3,
				"skipped": 1, "excluded": 1, "missing": 1, "deleted": 1,
			}
			if !maps.Equal(got, want) {
				t.Fatalf("got %v, want %v", got, want)
			}
			if info, err := out.Stat(); err != nil || info.Size() != 0 {
				t.Fatalf("wrote to stdout: %v %v", info, err)
			}

			after, err := os.ReadFile(dir + "/index.db")
			if err != nil || string(after) != string(before) {
				t.Fatalf("index changed: %v", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 {
				t.Fatalf("index folder changed: %v %v", entries, err)
			}
		})
	}
}

func TestReadTomunCountsEmpty(t *testing.T) {
	t.Chdir(t.TempDir())
	tomunIndex(t, home)
	if counts, err := readTomunCounts(); err != nil || counts == nil || len(counts) != 0 {
		t.Fatal(counts, err)
	}
}

func TestReadTomunCountsCreatesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	tomunRefused(t, errTomunIndex)
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	tomunRefused(t, errTomunIndex)
	if entries, err := os.ReadDir(home); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestReadTomunCountsUnreadable(t *testing.T) {
	for _, body := range []string{"", "secret text that is not a database"} {
		t.Chdir(t.TempDir())
		if err := os.Mkdir(home, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(home+"/index.db", []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		tomunRefused(t, errTomunRead)
		if got, err := os.ReadFile(home + "/index.db"); err != nil || string(got) != body {
			t.Fatalf("index changed: %q %v", got, err)
		}
	}
}

func TestReadTomunCountsConflict(t *testing.T) {
	t.Chdir(t.TempDir())
	tomunIndex(t, home, "active")
	tomunIndex(t, legacyHome, "active")
	tomunRefused(t, errTomunIndex)
}

func TestReadTomunCountsSymlink(t *testing.T) {
	other := filepath.Join(t.TempDir(), "other")
	tomunIndex(t, other, "active")

	t.Chdir(t.TempDir())
	if err := os.Symlink(other, home); err != nil {
		t.Skip("symbolic links are not available:", err)
	}
	tomunRefused(t, errTomunIndex)

	t.Chdir(t.TempDir())
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(other, "index.db"), home+"/index.db"); err != nil {
		t.Fatal(err)
	}
	tomunRefused(t, errTomunIndex)
}

func TestTomunReadOnlyRefusesWrites(t *testing.T) {
	t.Chdir(t.TempDir())
	tomunIndex(t, home, "active")
	db, err := sql.Open("sqlite", "file:"+home+"/index.db"+tomunReadOnly)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.Ping(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec("UPDATE files SET state='failed'"); err == nil {
		t.Fatal("read-only connection accepted a write")
	}
}
