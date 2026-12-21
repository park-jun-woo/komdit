//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestTranslatePosixClass ([: 접두 없음, 닫는 :] 없음, POSIX 클래스)
package index

import "testing"

func TestTranslatePosixClass(t *testing.T) {
	cases := []struct {
		glob string
		j    int
		out  string
		n    int
	}{
		{"[a", 0, `\[`, 1},
		{"[:alpha", 0, `\[`, 1},
		{"[:alpha:]", 0, "[:alpha:]", 9},
		{"x[:upper:]]", 1, "[:upper:]", 9},
	}
	for _, c := range cases {
		out, n := translatePosixClass(c.glob, c.j)
		if out != c.out || n != c.n {
			t.Errorf("translatePosixClass(%q, %d) = %q, %d; want %q, %d", c.glob, c.j, out, n, c.out, c.n)
		}
	}
}
