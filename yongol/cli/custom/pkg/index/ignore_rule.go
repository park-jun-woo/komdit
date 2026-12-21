//ff:type feature=parse type=util
//ff:what 컴파일된 ignore 패턴 한 줄 (부정 여부, 디렉토리 전용 여부, 경로 단계별 매처)
package index

// Adapted from github.com/boyter/gocodewalker v1.5.1 go-gitignore (fork of github.com/denormal/go-gitignore), MIT License, Copyright (c) 2016 Denormal Limited.

import "regexp"

// ignoreRule is one compiled ignore pattern.
// segs holds one matcher per path component; a nil entry stands for "**".
// Unanchored patterns are compiled with a leading "**" so they match at any depth.
type ignoreRule struct {
	negated bool
	dirOnly bool
	segs    []*regexp.Regexp
}
