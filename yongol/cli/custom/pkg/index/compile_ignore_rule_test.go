//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestCompileIgnoreRule (잘못된 패턴은 버리고, 나머지는 플래그를 맞게 세운다)
package index

import "testing"

func TestCompileIgnoreRule(t *testing.T) {
	for _, bad := range []string{"!", "/", "!/", "[abc", "foo\\", "[z-a]"} {
		if _, ok := compileIgnoreRule(bad); ok {
			t.Errorf("pattern %q: expected invalid", bad)
		}
	}
	rule, ok := compileIgnoreRule("!/build/")
	if !ok || !rule.negated || !rule.dirOnly || len(rule.segs) != 1 {
		t.Errorf("!/build/: got %+v ok=%v", rule, ok)
	}
	rule, _ = compileIgnoreRule("build")
	if len(rule.segs) != 2 || rule.segs[0] != nil {
		t.Errorf("unanchored pattern should get a leading **: %+v", rule)
	}
	if got := compileIgnorePatterns([]string{"[abc", "*.go"}); len(got) != 1 {
		t.Errorf("compileIgnorePatterns should drop invalid patterns, got %d rules", len(got))
	}
}
