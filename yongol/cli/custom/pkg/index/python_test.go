package index

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPythonName(t *testing.T) {
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	for _, c := range []struct {
		installed     []string
		unix, windows string
	}{
		{nil, "python", "python"},
		{[]string{"python3"}, "python3", "python"},
		{[]string{"python"}, "python", "python"},
		{[]string{"python", "python3"}, "python", "python"},
	} {
		dir := t.TempDir()
		for _, name := range c.installed {
			if err := os.WriteFile(filepath.Join(dir, name+suffix), nil, 0700); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", dir)
		want := c.unix
		if runtime.GOOS == "windows" {
			want = c.windows
		}
		if got := pythonName(); got != want {
			t.Errorf("%q: %s, want %s", c.installed, got, want)
		}
	}
}
