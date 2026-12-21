//ff:func feature=parse type=util control=iteration dimension=1
//ff:what glob의 [...] 문자 집합을 정규식 문자 집합으로 변환 ([!...]·[^...] 부정, 맨 앞 ] 리터럴)
//ff:why 닫히지 않은 [ 는 git(wildmatch)처럼 패턴 전체가 아무것도 맞추지 않게 오류로 돌린다
package index

import (
	"errors"
	"strings"
)

func translateGlobClass(glob string, i int) (string, int, error) {
	var b strings.Builder
	b.WriteString("[")
	j := i + 1
	if j < len(glob) && (glob[j] == '!' || glob[j] == '^') {
		b.WriteString("^")
		j++
	}
	if j < len(glob) && glob[j] == ']' {
		b.WriteString(`\]`)
		j++
	}
	for j < len(glob) {
		if glob[j] == ']' {
			return b.String() + "]", j + 1 - i, nil
		}
		item, n := translateGlobClassItem(glob, j)
		b.WriteString(item)
		j += n
	}
	return "", 0, errors.New("unterminated [ in ignore pattern")
}
