//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestTranslateGlobClassItem (이스케이프, 끝 백슬래시, POSIX 클래스, 일반 문자)
package index

import "testing"

func TestTranslateGlobClassItem(t *testing.T) {
	cases := []struct {
		glob string
		j    int
		out  string
		n    int
	}{
		{`\`, 0, `\\`, 1},
		{`\]`, 0, `\]`, 2},
		{`\한`, 0, "한", 4},
		{"[:digit:]", 0, "[:digit:]", 9},
		{"[x", 0, `\[`, 1},
		{"a", 0, "a", 1},
		{"한", 0, "한", 3},
	}
	for _, c := range cases {
		out, n := translateGlobClassItem(c.glob, c.j)
		if out != c.out || n != c.n {
			t.Errorf("translateGlobClassItem(%q, %d) = %q, %d; want %q, %d", c.glob, c.j, out, n, c.out, c.n)
		}
	}
}
