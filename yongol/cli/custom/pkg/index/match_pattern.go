//ff:func feature=parse type=util control=sequence
//ff:what ignoreRule 하나가 경로 단계 목록에 맞는지 판별 (디렉토리 전용 패턴은 디렉토리에만)
package index

func matchPattern(rule ignoreRule, parts []string, isDir bool) bool {
	if rule.dirOnly && !isDir {
		return false
	}
	return matchIgnoreSegments(parts, rule.segs)
}
