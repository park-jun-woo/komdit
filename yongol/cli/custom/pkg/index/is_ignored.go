//ff:func feature=parse type=util control=sequence
//ff:what 순회 중인 경로를 루트 기준 슬래시 상대 경로로 바꿔 ignore 제외 여부를 판별 (루트 자신은 제외하지 않음)
package index

import "path/filepath"

func isIgnored(root string, path string, isDir bool, rules []ignoreRule) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return false
	}
	return matchIgnore(filepath.ToSlash(rel), isDir, rules)
}
