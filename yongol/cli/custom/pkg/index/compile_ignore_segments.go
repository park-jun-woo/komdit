//ff:func feature=parse type=util control=iteration dimension=1
//ff:what 패턴의 경로 단계 목록을 단계별 정규식으로 컴파일 (** 단계는 nil)
package index

import "regexp"

func compileIgnoreSegments(parts []string) ([]*regexp.Regexp, bool) {
	segs := make([]*regexp.Regexp, 0, len(parts))
	for _, part := range parts {
		if part == "**" {
			segs = append(segs, nil)
			continue
		}
		re, err := globToRegexp(part)
		if err != nil {
			return nil, false
		}
		segs = append(segs, re)
	}
	return segs, true
}
