//ff:func feature=parse type=util control=iteration dimension=1
//ff:what ignore 한 줄의 끝 공백을 지우되 백슬래시로 이스케이프한 문자는 남긴다
package index

func trimIgnoreTrailingSpaces(line string) string {
	end := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '\\' && i+1 < len(line) {
			i++
			end = i + 1
			continue
		}
		if line[i] != ' ' {
			end = i + 1
		}
	}
	return line[:end]
}
