package index

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// scan and excludedPath must agree, or a skipped document would be settled as
// missing instead of excluded.
func TestScanExcludes(t *testing.T) {
	t.Chdir(t.TempDir())
	root := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	all := []string{"a/Private/keep.txt", "a/src/b.txt", "a/x.TXT", "keep.txt", "src/deep/c.txt", "z.log.txt"}
	for _, f := range all {
		must(os.MkdirAll(filepath.Join(root, filepath.Dir(f)), 0700))
		must(os.WriteFile(filepath.Join(root, f), []byte(f), 0600))
	}
	for _, c := range []struct {
		text string
		want []string
	}{
		{"", all},
		{"*\n", nil},
		{"/SRC\n", []string{"a/Private/keep.txt", "a/src/b.txt", "a/x.TXT", "keep.txt", "z.log.txt"}},
		{"\uFEFF*.txt\r\nprivate/\r\n!KEEP.txt\r\n", []string{"keep.txt"}},
		{"# note\n\nsrc/**\n[abc\n*.log.txt  \n", []string{"a/Private/keep.txt", "a/src/b.txt", "a/x.TXT", "keep.txt"}},
	} {
		must(os.WriteFile(".kmdignore", []byte(c.text), 0600))
		rules, err := workspaceRules()
		must(err)
		list, err := scan(t.Context(), root, rules)
		must(err)
		var got []string
		for _, r := range list {
			rel, err := filepath.Rel(root, r.path)
			must(err)
			got = append(got, filepath.ToSlash(rel))
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: scanned %q, want %q", c.text, got, c.want)
		}
		for _, f := range all {
			if excludedPath([]string{t.TempDir(), root}, filepath.Join(root, f), rules) == slices.Contains(c.want, f) {
				t.Errorf("%q: excludedPath(%q) disagrees with scan", c.text, f)
			}
		}
	}
}

func TestWorkspaceRulesUnreadable(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := workspaceRules(); err != nil {
		t.Fatalf("missing file: %v", err)
	}
	if err := os.Mkdir(".kmdignore", 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := workspaceRules(); err == nil {
		t.Fatal("unreadable .kmdignore accepted")
	}
}

// Whether Docs is the generated docs depends on the file system, not on the
// name or the operating system.
func TestScanSkipsFoldersNotNames(t *testing.T) {
	t.Chdir(t.TempDir())
	var want []string
	for _, c := range []struct{ reserved, user string }{
		{"docs", "Docs"}, {home, ".MDMAN"}, {legacyHome, ".KOMDIT"}, {".git", ".GIT"}, {"sub/.git", "sub/.Git"},
	} {
		for _, dir := range []string{c.reserved, c.user} {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(c.reserved, "generated.txt"), []byte("generated"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(c.user, "generated.txt")); err == nil {
			continue // One folder with two spellings.
		}
		if err := os.WriteFile(filepath.Join(c.user, "user.txt"), []byte(c.user), 0600); err != nil {
			t.Fatal(err)
		}
		want = append(want, c.user+"/user.txt")
	}
	// Below the working folder docs is an ordinary name.
	if err := os.MkdirAll("sub/docs", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("sub/docs/user.txt", []byte("sub"), 0600); err != nil {
		t.Fatal(err)
	}
	want = append(want, "sub/docs/user.txt")
	list, err := scan(t.Context(), ".", nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range list {
		got = append(got, filepath.ToSlash(r.path))
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("scanned %q, want %q", got, want)
	}
}

// A folder renamed only in letter case is still the generated one on Windows.
func TestScanSkipsRenamedDocs(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("Docs", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("Docs/a.txt", []byte("a"), 0600); err != nil {
		t.Fatal(err)
	}
	want := 1
	if _, err := os.Stat("docs"); err == nil {
		want = 0
	}
	list, err := scan(t.Context(), ".", nil)
	if err != nil || len(list) != want {
		t.Fatal(list, err)
	}
}
