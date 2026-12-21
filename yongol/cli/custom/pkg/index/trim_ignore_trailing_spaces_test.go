//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestTrimIgnoreTrailingSpaces (끝 공백은 지우고 \ 로 이스케이프한 공백은 남긴다)
package index

import "testing"

func TestTrimIgnoreTrailingSpaces(t *testing.T) {
	cases := map[string]string{
		"foo   ": "foo",
		`foo\ `:  `foo\ `,
		`foo\  `: `foo\ `,
		"  foo":  "  foo",
		"a b ":   "a b",
		"   ":    "",
		`foo\`:   `foo\`,
		`foo\\ `: `foo\\`,
		"":       "",
	}
	for in, want := range cases {
		if got := trimIgnoreTrailingSpaces(in); got != want {
			t.Errorf("trim(%q) = %q, want %q", in, got, want)
		}
	}
}
