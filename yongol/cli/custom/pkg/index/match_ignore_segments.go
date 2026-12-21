//ff:func feature=parse type=util control=sequence
//ff:what 경로 단계 목록이 패턴 단계 목록에 맞는지 재귀로 판별 (nil 단계는 **)
package index

// Adapted from github.com/boyter/gocodewalker v1.5.1 go-gitignore (fork of github.com/denormal/go-gitignore), MIT License, Copyright (c) 2016 Denormal Limited.

import "regexp"

func matchIgnoreSegments(parts []string, segs []*regexp.Regexp) bool {
	if len(segs) == 0 {
		return len(parts) == 0
	}
	if segs[0] == nil {
		return matchDoubleStar(parts, segs[1:])
	}
	if len(parts) == 0 || !segs[0].MatchString(parts[0]) {
		return false
	}
	return matchIgnoreSegments(parts[1:], segs[1:])
}
