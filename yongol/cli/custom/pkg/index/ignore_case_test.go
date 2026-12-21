//ff:type feature=parse type=util
//ff:what test: 제외 판정 표의 한 행 (패턴 줄, 상대 경로, 디렉토리 여부, 기대값)
package index

type ignoreCase struct {
	lines []string
	rel   string
	isDir bool
	want  bool
}
