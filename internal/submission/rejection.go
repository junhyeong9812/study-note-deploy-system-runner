package submission

import (
	"slices"
	"sort"
	"strings"
)

// 명세 §13 · §14 "거절하는 제출 파일" — 파일로 테스트 도구를 가리는 길을 막는다.

// rejectedFileNames 는 어느 깊이에 있든 거절하는 마지막 조각(pytest · 파이썬의 설정과 시작 훅).
var rejectedFileNames = map[string]bool{
	"conftest.py":      true,
	"pytest.ini":       true,
	"pyproject.toml":   true,
	"tox.ini":          true,
	"setup.cfg":        true,
	"setup.py":         true,
	"pytest.py":        true,
	"sitecustomize.py": true,
	"usercustomize.py": true,
}

// rejectedTopLevelNames 는 최상위에 두면 pytest 자신을 가리는 이름.
var rejectedTopLevelNames = map[string]bool{"pytest": true, "_pytest": true}

// topLevelName 은 경로가 만드는 최상위 모듈 · 패키지의 이름.
// 한 조각이면 `.py` 를 뗀 것(`.py` 가 아니면 모듈이 아니므로 ""), 두 조각 이상이면 첫 조각(폴더 = 패키지).
func topLevelName(path string) string {
	if first, _, nested := strings.Cut(path, "/"); nested {
		return first
	}
	if name, isModule := strings.CutSuffix(path, ".py"); isModule {
		return name
	}
	return ""
}

// RejectedPaths 는 거절하는 제출 경로를 전부(정렬) 돌려준다. 없으면 빈 목록.
func (parsed *Submission) RejectedPaths() []string {
	testPaths := map[string]bool{}
	testTopLevelNames := map[string]bool{}
	for _, file := range parsed.Tests {
		testPaths[file.Path] = true
		if name := topLevelName(file.Path); name != "" {
			testTopLevelNames[name] = true
		}
	}
	rejected := []string{}
	for _, file := range parsed.Files {
		if isRejected(file.Path, testPaths, testTopLevelNames) {
			rejected = append(rejected, file.Path)
		}
	}
	sort.Strings(rejected)
	return rejected
}

// bytecodeDirectory 는 어느 깊이에 있든 그 아래를 거절하는 폴더(바이트코드의 자리 — 명세 §16).
const bytecodeDirectory = "__pycache__"

func isRejected(path string, testPaths, testTopLevelNames map[string]bool) bool {
	segments := strings.Split(path, "/")
	lastSegment := segments[len(segments)-1]
	if rejectedFileNames[lastSegment] || strings.HasSuffix(lastSegment, ".pth") {
		return true
	}
	// 바이트코드는 내용이 UTF-8 이어도 거절한다(명세 §16).
	if strings.HasSuffix(lastSegment, ".pyc") || strings.HasSuffix(lastSegment, ".pyo") || slices.Contains(segments[:len(segments)-1], bytecodeDirectory) {
		return true
	}
	name := topLevelName(path)
	if name == "" {
		return false
	}
	if rejectedTopLevelNames[name] || pythonStandardLibraryNames[name] {
		return true
	}
	// 테스트 쪽 최상위 이름을 가리는 것 — 단 경로까지 같으면 테스트의 것으로 덮이므로 거절하지 않는다.
	return testTopLevelNames[name] && !testPaths[path]
}
