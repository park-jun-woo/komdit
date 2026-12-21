//ff:func feature=parse type=util control=sequence
//ff:what test helper: .kmdignore 줄 목록을 컴파일해 상대 경로 하나의 제외 여부를 반환
package index

func ignoredBy(lines []string, rel string, isDir bool) bool {
	return matchIgnore(rel, isDir, compileIgnorePatterns(lines))
}
