//ff:func feature=parse type=util control=selection
//ff:what [...] 안의 원소 하나(이스케이프, [:class:], 일반 문자)를 정규식 문자 집합 원소로 변환
package index

import (
	"regexp"
	"unicode/utf8"
)

func translateGlobClassItem(glob string, j int) (string, int) {
	switch glob[j] {
	case '\\':
		if j+1 >= len(glob) {
			return `\\`, 1
		}
		r, n := utf8.DecodeRuneInString(glob[j+1:])
		return regexp.QuoteMeta(string(r)), 1 + n
	case '[':
		return translatePosixClass(glob, j)
	default:
		r, n := utf8.DecodeRuneInString(glob[j:])
		return string(r), n
	}
}
