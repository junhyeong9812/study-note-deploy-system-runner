package submission

import (
	"sort"

	"runner/internal/language"
)

// RejectedPaths 는 거절하는 제출 경로를 전부(정렬) 돌려준다 — 요청의 언어의 규칙만 건다(명세 §26 · 규칙은 internal/language). 없으면 빈 목록.
func (parsed *Submission) RejectedPaths() []string {
	settings, _ := language.Lookup(parsed.Language) // Parse 가 아는 이름만 받았다
	rejected := append([]string{}, settings.RejectedPaths(pathsOf(parsed.Files), pathsOf(parsed.Tests))...)
	sort.Strings(rejected)
	return rejected
}

func pathsOf(files []File) []string {
	paths := make([]string, 0, len(files))
	for _, file := range files {
		paths = append(paths, file.Path)
	}
	return paths
}
