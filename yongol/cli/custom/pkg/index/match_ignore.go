//ff:func feature=parse type=util control=iteration dimension=1
//ff:what 루트 기준 상대 경로가 ignore로 제외되는지 판별 (마지막에 맞은 패턴이 이긴다)
//ff:why 부모 디렉토리가 제외되면 그 안은 ! 로 되살릴 수 없다는 규칙은 WalkFiles가 제외한 디렉토리로 내려가지 않는 것으로 지킨다
package index

// Adapted from github.com/boyter/gocodewalker v1.5.1 go-gitignore (fork of github.com/denormal/go-gitignore), MIT License, Copyright (c) 2016 Denormal Limited.

import "strings"

func matchIgnore(rel string, isDir bool, rules []ignoreRule) bool {
	parts := strings.Split(rel, "/")
	for i := len(rules) - 1; i >= 0; i-- {
		if matchPattern(rules[i], parts, isDir) {
			return !rules[i].negated
		}
	}
	return false
}
