//ff:func feature=parse type=util control=sequence
//ff:what [...] 안의 [:alpha:] 같은 POSIX 문자 클래스를 그대로 옮기고, 아니면 [ 를 리터럴로 옮긴다
package index

import "strings"

func translatePosixClass(glob string, j int) (string, int) {
	if !strings.HasPrefix(glob[j:], "[:") {
		return `\[`, 1
	}
	end := strings.Index(glob[j+2:], ":]")
	if end < 0 {
		return `\[`, 1
	}
	n := 2 + end + 2
	return glob[j : j+n], n
}
