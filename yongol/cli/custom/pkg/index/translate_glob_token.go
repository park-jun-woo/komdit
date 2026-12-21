//ff:func feature=parse type=util control=selection
//ff:what glob의 i 위치 토큰 하나를 정규식 조각으로 바꾸고 소비한 바이트 수를 반환
package index

import (
	"errors"
	"regexp"
	"unicode/utf8"
)

func translateGlobToken(glob string, i int) (string, int, error) {
	switch glob[i] {
	case '*':
		return "[^/]*", 1, nil
	case '?':
		return "[^/]", 1, nil
	case '[':
		return translateGlobClass(glob, i)
	case '\\':
		if i+1 >= len(glob) {
			return "", 0, errors.New("trailing backslash in ignore pattern")
		}
		r, n := utf8.DecodeRuneInString(glob[i+1:])
		return regexp.QuoteMeta(string(r)), 1 + n, nil
	default:
		r, n := utf8.DecodeRuneInString(glob[i:])
		return regexp.QuoteMeta(string(r)), n, nil
	}
}
