//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestTranslateGlobToken (*, ?, [...], 이스케이프, 끝 백슬래시, 일반 문자)
package index

import "testing"

func TestTranslateGlobToken(t *testing.T) {
	cases := []struct {
		glob    string
		i       int
		tok     string
		n       int
		wantErr bool
	}{
		{"*", 0, "[^/]*", 1, false},
		{"?", 0, "[^/]", 1, false},
		{"[ab]", 0, "[ab]", 4, false},
		{"[ab", 0, "", 0, true},
		{`\`, 0, "", 0, true},
		{`\*`, 0, `\*`, 2, false},
		{`\한`, 0, "한", 4, false},
		{".", 0, `\.`, 1, false},
		{"한", 0, "한", 3, false},
	}
	for _, c := range cases {
		tok, n, err := translateGlobToken(c.glob, c.i)
		if (err != nil) != c.wantErr {
			t.Errorf("translateGlobToken(%q, %d) err = %v, wantErr %v", c.glob, c.i, err, c.wantErr)
			continue
		}
		if tok != c.tok || n != c.n {
			t.Errorf("translateGlobToken(%q, %d) = %q, %d; want %q, %d", c.glob, c.i, tok, n, c.tok, c.n)
		}
	}
}
