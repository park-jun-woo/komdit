package index

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLifecycle(t *testing.T) {
	t.Chdir(t.TempDir())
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
	calls := 0
	sync := func(want int) {
		t.Helper()
		tx, e := db.Begin()
		must(e)
		defer tx.Rollback()
		n, e := syncFiles(tx, func(p, _ string) (string, error) {
			calls++
			raw, e := os.ReadFile(p)
			if string(raw) == "bad" {
				return "", errors.New("broken")
			}
			return string(raw), e
		})
		must(e)
		must(tx.Commit())
		if n != want {
			t.Fatalf("failed %d, want %d", n, want)
		}
	}
	check := func(name, want string) {
		t.Helper()
		data, e := os.ReadFile("docs/" + name + ".md")
		if want == "" && os.IsNotExist(e) {
			return
		}
		must(e)
		if want == "" || !strings.Contains(string(data), want) {
			t.Fatalf("%s expected %q, got %s", name, want, data)
		}
	}
	write := func(p, s string) { must(os.WriteFile(p, []byte(s), 0600)) }
	write("원본.hwp", "v1")
	sync(0)
	must(os.Rename("원본.hwp", "이동 문서.hwp"))
	write("복사.hwp", "v1")
	sync(0)
	check("000001", "이동 문서.hwp")
	check("000002", "복사.hwp")
	if calls != 1 {
		t.Fatalf("converted %d", calls)
	}
	write("이동 문서.hwp", "v2")
	sync(0)
	check("000001", "v2")
	must(os.Rename("복사.hwp", "보관.bak"))
	write("이동 문서.hwp", "bad")
	sync(1)
	check("000001", "")
	check("000002", deletedNotice+"v1")
	write("이동 문서.hwp", "v3")
	sync(0)
	check("000001", "v3")
	check("000002", deletedNotice+"v1")
}
func TestRejectExistingDocs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("docs", 0700); err != nil {
		t.Fatal(err)
	}
	if run("init") == nil {
		t.Fatal("adopted existing docs")
	}
}

func TestSeparateSource(t *testing.T) {
	wd, root := t.TempDir(), t.TempDir()
	t.Chdir(wd)
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	file := filepath.Join(root, "원본.txt")
	must(os.WriteFile("local.txt", []byte("ignore"), 0600))
	must(os.WriteFile(file, []byte("version one"), 0600))
	must(initialize(root))
	must(run("sync"))
	check := func(text string) {
		t.Helper()
		entries, err := os.ReadDir("docs")
		must(err)
		if len(entries) != 1 {
			t.Fatalf("copies: %d", len(entries))
		}
		b, err := os.ReadFile("docs/000001.md")
		must(err)
		if !strings.Contains(string(b), text) || !strings.Contains(string(b), "원본.txt") {
			t.Fatal("wrong document")
		}
	}
	check("version one")
	must(os.WriteFile(file, []byte("version two"), 0600))
	must(run("sync"))
	check("version two")
	files, err := os.ReadDir(root)
	must(err)
	if len(files) != 1 {
		t.Fatal("wrote to source")
	}
	must(os.Rename(root, root+"-offline"))
	defer os.Rename(root+"-offline", root)
	if run("sync") == nil {
		t.Fatal("offline source accepted")
	}
	check("version two")
}

func TestRejectInvalidSource(t *testing.T) {
	root := t.TempDir()
	wd := filepath.Join(root, "out")
	if e := os.Mkdir(wd, 0700); e != nil {
		t.Fatal(e)
	}
	t.Chdir(wd)
	for _, src := range []string{"", "missing", root} {
		if initialize(src) == nil {
			t.Fatal("invalid source accepted")
		}
		if _, err := os.Stat(home); !os.IsNotExist(err) {
			t.Fatal("partial init")
		}
	}
}
