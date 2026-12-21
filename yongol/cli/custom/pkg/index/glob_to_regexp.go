//ff:func feature=parse type=util control=iteration dimension=1
//ff:what 경로 단계 하나의 glob(*, ?, [...], \ 이스케이프)을 고정 정규식으로 변환
//ff:why 단계마다 따로 맞추므로 *·?·[...]가 / 를 넘지 않는다
package index

import (
	"regexp"
	"strings"
)

func globToRegexp(glob string) (*regexp.Regexp, error) {
	var b strings.Builder
	b.WriteString("(?i)^")
	for i := 0; i < len(glob); {
		tok, n, err := translateGlobToken(glob, i)
		if err != nil {
			return nil, err
		}
		b.WriteString(tok)
		i += n
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}
