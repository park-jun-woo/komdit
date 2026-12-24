package index

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// legacySync opens the index the way execute does and counts conversions.
func legacySync(t *testing.T, want int) {
	t.Helper()
	dir, err := indexHome()
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", dir+"/index.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	calls := 0
	err = runSync(db, func(path, _ string) (string, error) {
		calls++
		raw, err := os.ReadFile(path)
		return string(raw), err
	})
	if err != nil || calls != want {
		t.Fatalf("conversions=%d want=%d err=%v", calls, want, err)
	}
}

func TestLegacyIndex(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		raw, err := os.ReadFile(path)
		must(err)
		return string(raw)
	}
	missing := func(path string) {
		t.Helper()
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("unexpected %s: %v", path, err)
		}
	}
	source := t.TempDir()
	must(initialize(source))
	must(os.Rename(home, legacyHome))
	for _, name := range []string{"a.txt", "b.txt"} {
		must(os.WriteFile(filepath.Join(source, name), []byte("body "+name), 0600))
	}
	legacySync(t, 2)
	first := read("docs/000001.md")
	if !strings.HasPrefix(first, "---\nkomdit_id: 1\n") {
		t.Fatal(first)
	}

	// The real commands keep using the old folder without touching the copies.
	before, err := os.Stat("docs/000001.md")
	must(err)
	for _, op := range []string{"sync", "retry", "status", "list"} {
		must(execute(op))
	}
	after, err := os.Stat("docs/000001.md")
	must(err)
	if !os.SameFile(before, after) || read("docs/000001.md") != first {
		t.Fatal("legacy copy rewritten")
	}
	missing(home)

	// Ignore rules move copies into the old folder and restore them from cache.
	must(os.WriteFile(".kmdignore", []byte("a.txt\n"), 0600))
	legacySync(t, 0)
	missing("docs/000001.md")
	if read(legacyHome+"/inactive/000001.md") != first {
		t.Fatal("inactive copy changed")
	}
	must(os.WriteFile(".kmdignore", nil, 0600))
	legacySync(t, 0)
	if read("docs/000001.md") != first {
		t.Fatal("copy not restored")
	}

	// Page checkpoints also stay in the old folder.
	r := &record{path: "scan.pdf", digest: "digest"}
	pages, err := openPDFPages()
	must(err)
	_, err = pages.Exec("INSERT INTO pages VALUES (?,?,?)", ocrKey(r, 3), 1, "saved")
	must(err)
	must(pages.Close())
	if _, err = os.Stat(legacyHome + "/pdf-pages.db"); err != nil {
		t.Fatal(err)
	}
	pages, err = openPDFPages()
	must(err)
	progress, err := resumePDF(pages, r)
	must(err)
	must(pages.Close())
	if progress.pages[1] != "saved" {
		t.Fatal(progress.pages)
	}

	// Neither init nor a source folder may take over the old index.
	if initialize(source) == nil || execute("add", legacyHome) == nil {
		t.Fatal("legacy index not protected")
	}
	must(os.Rename("docs", "docs-moved"))
	if initialize(source) == nil {
		t.Fatal("initialized next to a legacy index")
	}
	missing("docs")
	must(os.Rename("docs-moved", "docs"))
	missing(home)

	// A folder renamed by hand keeps its IDs and cache.
	must(os.Rename(legacyHome, home))
	legacySync(t, 0)
	if got := read("docs/000001.md"); got != strings.Replace(first, "komdit_id", "mdman_id", 1) {
		t.Fatal(got)
	}
	entries, err := os.ReadDir("docs")
	must(err)
	if len(entries) != 2 {
		t.Fatalf("copies: %d", len(entries))
	}
	missing(legacyHome)
}

func TestLegacyIndexConflict(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("MDMAN_OCR_MODEL", "")
	source := t.TempDir()
	if err := initialize(source); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "a.txt"), []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	legacySync(t, 1)
	if err := os.Mkdir(legacyHome, 0700); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(home + "/index.db")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(legacyHome+"/index.db", index, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(source, "b.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	refused := func(name string, err error) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), home) || !strings.Contains(err.Error(), legacyHome) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, op := range []string{"sync", "retry", "status", "list"} {
		refused(op, execute(op))
	}
	refused("add", execute("add", t.TempDir()))
	refused("remove", execute("remove", source))
	refused("publish", publish(&record{id: 1, state: "deleted"}, ""))
	_, err = openPDFPages()
	refused("pages", err)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	refused("watch", watch(ctx))
	if initialize(source) == nil {
		t.Fatal("initialized over two indexes")
	}
	for _, dir := range []string{home, legacyHome} {
		got, err := os.ReadFile(dir + "/index.db")
		if err != nil || string(got) != string(index) {
			t.Fatalf("%s changed: %v", dir, err)
		}
	}
	entries, err := os.ReadDir("docs")
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
}

func TestScanSkipsIndexFolders(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{home, legacyHome, "sub/" + home, "sub/" + legacyHome, "normal"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, "a.txt"), []byte("a"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	list, err := scan(t.Context(), root, nil)
	if err != nil || len(list) != 1 || list[0].path != filepath.Join(root, "normal", "a.txt") {
		t.Fatal(list, err)
	}
}

func TestLegacySettings(t *testing.T) {
	for _, name := range []string{"OCR_MODEL", "IMAGE_MODEL", "OCR_MIN_LINES", "IMAGE_PARALLEL"} {
		t.Setenv("MDMAN_"+name, "") // Restores the caller's value after the test.
		if err := os.Unsetenv("MDMAN_" + name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("KOMDIT_OCR_MODEL", "old")
	t.Setenv("KOMDIT_IMAGE_MODEL", "")
	t.Setenv("KOMDIT_OCR_MIN_LINES", "5")
	t.Setenv("KOMDIT_IMAGE_PARALLEL", "2")
	check := func(engine string, lines, parallel int) {
		t.Helper()
		if got := converter("a.png"); got != engine {
			t.Fatalf("converter %q want %q", got, engine)
		}
		if got, err := minOCRLines(); err != nil || got != lines {
			t.Fatal(got, err)
		}
		if got, err := imageParallel(); err != nil || got != parallel {
			t.Fatal(got, err)
		}
	}
	check(paddle, 5, 2)
	t.Setenv("KOMDIT_OCR_MODEL", "")
	t.Setenv("KOMDIT_IMAGE_MODEL", "old")
	check(qwen, 5, 2)
	t.Setenv("MDMAN_OCR_MIN_LINES", "4")
	t.Setenv("MDMAN_IMAGE_PARALLEL", "3")
	check(qwen, 4, 3)
	t.Setenv("MDMAN_IMAGE_MODEL", "")
	check("", 4, 3)
}

func TestLegacyModelReachesWorker(t *testing.T) {
	if os.Getenv("MDMAN_TEST_MODEL_ENV") == "1" {
		_ = json.NewEncoder(os.Stdout).Encode(map[string]string{"page": os.Getenv("MDMAN_OCR_MODEL")})
		os.Exit(0)
	}
	t.Setenv("MDMAN_TEST_MODEL_ENV", "1")
	t.Setenv("KOMDIT_OCR_MODEL", "old")
	t.Setenv("MDMAN_OCR_MODEL", "new")
	for _, want := range []string{"new", "old"} {
		var w ocrWorker
		if err := w.open(exec.Command(os.Args[0], "-test.run=^TestLegacyModelReachesWorker$")); err != nil {
			t.Fatal(err)
		}
		reply, err := w.read()
		w.stop()
		if err != nil || reply.Page == nil || *reply.Page != want {
			t.Fatalf("want %q: %+v %v", want, reply, err)
		}
		if err = os.Unsetenv("MDMAN_OCR_MODEL"); err != nil {
			t.Fatal(err)
		}
	}
}
