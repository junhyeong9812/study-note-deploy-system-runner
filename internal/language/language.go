// Package language 는 언어 설정 한 덩어리다(명세 §5 "언어 하나 = 설정 한 덩어리" · §26 · §27 · §28).
// 요청의 language 가 이것을 고른다 — 이미지(설정의 이름) · 고정 명령 · 환경 변수 · 결과의 자리와 읽는 법 · 빌드 실패의 표식 ·
// "종료 코드를 본다" · 알림 글 · 거절 규칙. 값은 모두 이 패키지의 것이고 요청의 글이 바꾸지 못한다.
package language

import (
	"sort"

	"runner/internal/verdict"
)

// 언어의 이름 — 요청의 language · RUNNER_LANGUAGES 에 쓰는 낱말(대소문자 그대로).
const (
	Python     = "python"
	JavaScript = "javascript"
	TypeScript = "typescript"
	Java       = "java"
	Kotlin     = "kotlin"
	Go         = "go"
	Rust       = "rust"
)

// 컨테이너 안의 자리(명세 §15 "파일의 자리와 소유") — execution 이 이 자리에 파일을 넣고 꺼내며, 고정 명령이 이 자리를 쓴다.
const (
	SourceDirectory  = "/work/src"            // 제출물 위에 테스트를 덮은 것 — root 소유 · 파일 0444 · 폴더 0555 · 실행 폴더
	ScratchDirectory = "/work/tmp"            // uid 10001 이 쓰는 곳 — TMPDIR · HOME · 결과 파일
	ResultFilePath   = "/work/tmp/result.xml" // 고정 명령이 남기는 JUnit XML
)

// Settings 는 언어 하나의 설정.
type Settings struct {
	Name              string
	ImageVariable     string                                     // 이미지를 정하는 설정의 이름(값은 configuration 이 읽는다)
	Command           []string                                   // 고정 명령(실행 폴더 SourceDirectory · uid 10001)
	Environment       []string                                   // 컨테이너에 넘기는 환경 변수의 전부(호스트의 것을 넘기지 않는다)
	ResultPath        string                                     // 결과 파일의 자리
	ReadResult        func([]byte) ([]verdict.TestResult, error) // 결과 파일을 읽는 법
	BuildFailedMarker string                                     // 고정 명령이 빌드 단계의 실패를 알리는 표식의 자리(빌드 단계가 없으면 빔)
	ExitCodeLowers    bool                                       // 종료 코드를 본다 — 결과대로 passed 인데 0 이 아니면 tool_failed(명세 §28)
	Notice            string                                     // 응답의 설명 — "통과"가 보장하는 범위
	RejectedPaths     func(files, tests []string) []string       // 거절하는 제출 경로(차례는 상관없다) — 그 언어의 규칙만
	// RunsWorkspaceExecutables 는 테스트 실행 파일을 작업 자리에 만들어 돌린다 — 참이면 작업 볼륨에서 noexec 를 뺀다(명세 12-23 덧붙임 · §26 — Go · Rust 만).
	// 작업 볼륨의 옵션을 가르는 유일한 칸이다(execution 의 workVolumeDriverOptions). 나머지 격리는 언어와 상관없이 하나다.
	RunsWorkspaceExecutables bool
}

var table = map[string]Settings{
	Python:     python,
	JavaScript: node(JavaScript),
	TypeScript: node(TypeScript),
	Java:       jvm(Java),
	Kotlin:     jvm(Kotlin),
	Go:         golang,
	Rust:       rust,
}

// Lookup 은 이름의 설정. 러너가 모르는 이름이면 ok=false.
func Lookup(name string) (settings Settings, ok bool) {
	settings, ok = table[name]
	return settings, ok
}

// Names 는 러너가 아는 언어의 이름(정렬).
func Names() []string {
	names := make([]string, 0, len(table))
	for name := range table {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
