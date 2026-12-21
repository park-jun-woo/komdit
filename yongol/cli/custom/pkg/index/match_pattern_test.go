//ff:func feature=parse type=util control=sequence
//ff:what test: TestMatchPattern (앞·중간 / 는 루트 고정, / 가 없으면 어느 깊이든)
package index

import "testing"

func TestMatchPattern(t *testing.T) {
	expectIgnored(t, []ignoreCase{
		{[]string{"foo"}, "foo", false, true},
		{[]string{"foo"}, "a/b/foo", true, true},
		{[]string{"/foo"}, "foo", true, true},
		{[]string{"/foo"}, "src/foo", true, false},
		{[]string{"foo/bar"}, "foo/bar", false, true},
		{[]string{"foo/bar"}, "x/foo/bar", false, false},
		{[]string{"/src/foo"}, "src/foo", true, true},
		{[]string{"x/build"}, "x/build", true, true},
		{[]string{"x/build"}, "build", true, false},
		// case insensitive
		{[]string{"*.GO"}, "a.go", false, true},
	})
}
