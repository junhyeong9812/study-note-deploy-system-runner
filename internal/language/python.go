package language

import (
	"slices"
	"strings"

	"runner/internal/verdict"
)

// python 은 Python(pytest)의 설정 — 명세 §14 · §15 · §16 의 값 그대로(이 패키지로 옮기기 전 execution · submission 에 있던 것).
var python = Settings{
	Name:          Python,
	ImageVariable: "RUNNER_IMAGE_PYTHON",
	// 고정 명령(명세 §14). 실행 폴더를 모듈 경로 앞에 두지 않고(-P) 러너의 고정 설정(-c)으로 돈다.
	// --rootdir 를 실행 폴더로 고정해 테스트 이름이 실행 폴더 기준(`test_one::test_ok`)이 되게 한다.
	Command: []string{
		"python", "-P", "-m", "pytest",
		"-c", "/etc/runner/pytest.ini", "--rootdir=" + SourceDirectory,
		"-p", "no:cacheprovider",
		"--junitxml=" + ResultFilePath,
		"-q",
	},
	Environment: []string{
		"PATH=/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG=C.UTF-8",
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONUNBUFFERED=1",
		"HOME=" + ScratchDirectory,
		"TMPDIR=" + ScratchDirectory,
	},
	ResultPath: ResultFilePath,
	ReadResult: verdict.ParseJUnit,
	// 통과는 결과 파일로만 정한다 — 종료 코드를 보지 않는다(명세 §13 ⑤ os._exit(0)).
	ExitCodeLowers: false,
	Notice: "통과는 결과 파일(JUnit XML)의 테스트 이름이 기대 목록과 정확히 같고 전부 통과일 때만이다. " +
		"러너는 정직한 풀이와 실수를 가르고, 파일로 테스트 도구를 가리는 길과 실행 중에 테스트 파일을 고치는 길을 막는다. " +
		"테스트와 풀이가 한 프로세스에서 도는 한, 같은 프로세스 안에서 일부러 결과를 지어내는 코드(pytest 내부 바꾸기 · 결과 파일을 직접 쓰기 · sys.modules 바꾸기)는 막지 못한다.",
	RejectedPaths: pythonRejectedPaths,
}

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

// pythonRejectedPaths 는 files 가운데 Python 의 규칙에 걸리는 경로.
func pythonRejectedPaths(files, tests []string) []string {
	testPaths := map[string]bool{}
	testTopLevelNames := map[string]bool{}
	for _, path := range tests {
		testPaths[path] = true
		if name := topLevelName(path); name != "" {
			testTopLevelNames[name] = true
		}
	}
	var rejected []string
	for _, path := range files {
		if isRejectedByPython(path, testPaths, testTopLevelNames) {
			rejected = append(rejected, path)
		}
	}
	return rejected
}

// bytecodeDirectory 는 어느 깊이에 있든 그 아래를 거절하는 폴더(바이트코드의 자리 — 명세 §16).
const bytecodeDirectory = "__pycache__"

func isRejectedByPython(path string, testPaths, testTopLevelNames map[string]bool) bool {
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
