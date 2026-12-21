//ff:func feature=parse type=util control=sequence
//ff:what test: TestIsKMDIgnored (루트 자신은 제외하지 않고, 하위 경로는 루트 기준으로 판정)
package index

import (
	"path/filepath"
	"testing"
)

func TestIsKMDIgnored(t *testing.T) {
	rules := compileIgnorePatterns([]string{"*"})
	root := filepath.Join("some", "root")
	if isIgnored(root, root, true, rules) {
		t.Error("root itself must never be ignored")
	}
	if !isIgnored(root, filepath.Join(root, "a", "b.go"), false, rules) {
		t.Error("expected root/a/b.go to be ignored by *")
	}
	anchored := compileIgnorePatterns([]string{"/src"})
	if !isIgnored(root, filepath.Join(root, "src"), true, anchored) {
		t.Error("/src should be anchored at the walk root")
	}
	if isIgnored(root, filepath.Join(root, "a", "src"), true, anchored) {
		t.Error("/src must not match a/src")
	}
}
