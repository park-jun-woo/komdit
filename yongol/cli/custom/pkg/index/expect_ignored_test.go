//ff:func feature=parse type=util control=iteration dimension=1
//ff:what test helper: (패턴, 경로, 디렉토리 여부, 기대값) 표를 돌려 제외 판정을 확인
package index

import "testing"

func expectIgnored(t *testing.T, cases []ignoreCase) {
	t.Helper()
	for _, c := range cases {
		if got := ignoredBy(c.lines, c.rel, c.isDir); got != c.want {
			t.Errorf("patterns %q, path %q (dir=%v): got %v, want %v", c.lines, c.rel, c.isDir, got, c.want)
		}
	}
}
