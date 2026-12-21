//ff:func feature=parse type=util control=sequence
//ff:what test: TestMatchKMDIgnore
package index

import "testing"

func TestMatchKMDIgnore(t *testing.T) {
	rules := compileIgnorePatterns([]string{"vendor/", "*.log"})
	if !matchIgnore("vendor", true, rules) {
		t.Error("expected vendor/ to match vendor dir")
	}
	if !matchIgnore("a/b.log", false, rules) {
		t.Error("expected *.log to match a/b.log")
	}
	if matchIgnore("a/main.go", false, rules) {
		t.Error("expected main.go not to match any pattern")
	}
}
