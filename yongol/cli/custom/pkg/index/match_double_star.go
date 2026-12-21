//ff:func feature=parse type=util control=sequence
//ff:what ** 단계가 경로 단계 0개 이상(끝의 ** 는 1개 이상)을 삼키며 나머지 패턴과 맞는지 판별
//ff:why git 명세: a/** 는 a 안의 모든 것이지 a 자신이 아니다. 원본(denormal)은 a 자신도 맞춰 a/**/ 판정이 git과 달랐다
package index

// Adapted from github.com/boyter/gocodewalker v1.5.1 go-gitignore (fork of github.com/denormal/go-gitignore), MIT License, Copyright (c) 2016 Denormal Limited.

import "regexp"

func matchDoubleStar(parts []string, rest []*regexp.Regexp) bool {
	if len(rest) == 0 {
		return len(parts) > 0
	}
	if matchIgnoreSegments(parts, rest) {
		return true
	}
	return len(parts) > 0 && matchDoubleStar(parts[1:], rest)
}
