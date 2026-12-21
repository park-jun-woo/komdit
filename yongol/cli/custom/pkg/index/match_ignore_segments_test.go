//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test: TestMatchIgnoreSegments (빈 패턴, ** 단계, 단계 불일치, 경로 소진, 재귀 일치)
package index

import "testing"

func TestMatchIgnoreSegments(t *testing.T) {
	cases := []struct {
		parts   []string
		pattern []string
		want    bool
	}{
		{nil, nil, true},
		{[]string{"a"}, nil, false},
		{[]string{"a", "b"}, []string{"**", "b"}, true},
		{[]string{"a", "b"}, []string{"a", "b"}, true},
		{[]string{"a"}, []string{"a", "b"}, false},
		{[]string{"x", "b"}, []string{"a", "b"}, false},
	}
	for _, c := range cases {
		segs, ok := compileIgnoreSegments(c.pattern)
		if !ok {
			t.Fatalf("compileIgnoreSegments(%v) failed", c.pattern)
		}
		if got := matchIgnoreSegments(c.parts, segs); got != c.want {
			t.Errorf("matchIgnoreSegments(%v, %v) = %v, want %v", c.parts, c.pattern, got, c.want)
		}
	}
}
