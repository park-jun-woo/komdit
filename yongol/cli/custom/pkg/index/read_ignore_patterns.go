//ff:func feature=parse type=util control=iteration dimension=1
//ff:what ignore 파일을 읽어 빈 줄·주석을 뺀 패턴 줄 목록을 반환 (없으면 빈 목록)
//ff:why gitignore 명세대로 앞 공백은 남기고 끝 공백만 지운다(\ 로 이스케이프한 공백은 남김)
package index

import (
	"os"
	"strings"
)

// readIgnorePatterns reads a ignore file and returns its pattern lines in order.
// Blank lines and lines starting with '#' are skipped; unescaped trailing
// spaces are removed. Returns nil if the file doesn't exist.
func readIgnorePatterns(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var patterns []string
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\uFEFF"), "\n") {
		line = trimIgnoreTrailingSpaces(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns, nil
}
