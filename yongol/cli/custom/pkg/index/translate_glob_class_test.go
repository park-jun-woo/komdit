//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestTranslateGlobClass (부정 !·^, 맨 앞 ], 원소 변환, 닫히지 않은 [)
package index

import "testing"

func TestTranslateGlobClass(t *testing.T) {
	cases := []struct {
		glob    string
		out     string
		n       int
		wantErr bool
	}{
		{"[ab]", "[ab]", 4, false},
		{"[!a]", "[^a]", 4, false},
		{"[^a]", "[^a]", 4, false},
		{"[]a]", `[\]a]`, 4, false},
		{"[!]]", `[^\]]`, 4, false},
		{"[[:alpha:]]", "[[:alpha:]]", 11, false},
		{"[", "", 0, true},
		{"[!", "", 0, true},
		{"[]", "", 0, true},
		{"[ab", "", 0, true},
	}
	for _, c := range cases {
		out, n, err := translateGlobClass(c.glob, 0)
		if (err != nil) != c.wantErr {
			t.Errorf("translateGlobClass(%q) err = %v, wantErr %v", c.glob, err, c.wantErr)
			continue
		}
		if out != c.out || n != c.n {
			t.Errorf("translateGlobClass(%q) = %q, %d; want %q, %d", c.glob, out, n, c.out, c.n)
		}
	}
}
