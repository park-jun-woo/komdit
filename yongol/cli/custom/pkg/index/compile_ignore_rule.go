//ff:func feature=parse type=util control=sequence
//ff:what ignore 패턴 한 줄을 ignoreRule로 컴파일 (! 부정, 끝 / 디렉토리 전용, 앞·중간 / 루트 고정)
package index

// Adapted from github.com/boyter/gocodewalker v1.5.1 go-gitignore (fork of github.com/denormal/go-gitignore), MIT License, Copyright (c) 2016 Denormal Limited.

import "strings"

func compileIgnoreRule(line string) (ignoreRule, bool) {
	rule := ignoreRule{}
	if strings.HasPrefix(line, "!") {
		rule.negated = true
		line = line[1:]
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	anchored := strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	if line == "" {
		return rule, false
	}

	parts := strings.Split(line, "/")
	if !anchored {
		parts = append([]string{"**"}, parts...)
	}
	segs, ok := compileIgnoreSegments(parts)
	rule.segs = segs
	return rule, ok
}
