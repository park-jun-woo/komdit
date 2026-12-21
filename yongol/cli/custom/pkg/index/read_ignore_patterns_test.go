//ff:func feature=parse type=util control=sequence
//ff:what test: TestParseKMDIgnore
package index

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseKMDIgnore(t *testing.T) {
	// non-existent file → nil
	if got, err := readIgnorePatterns(filepath.Join(t.TempDir(), "nope")); err != nil || got != nil {
		t.Errorf("missing file: want nil, got %v", got)
	}

	// file with comments and blank lines → only real patterns
	dir := t.TempDir()
	path := filepath.Join(dir, ".kmdignore")
	if err := os.WriteFile(path, []byte("# comment\n\nvendor/\n*.tmp\n"), 0644); err != nil {
		t.Fatal(err)
	}
	patterns, err := readIgnorePatterns(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(patterns) != 2 || patterns[0] != "vendor/" || patterns[1] != "*.tmp" {
		t.Errorf("patterns = %v, want [vendor/ *.tmp]", patterns)
	}
}
