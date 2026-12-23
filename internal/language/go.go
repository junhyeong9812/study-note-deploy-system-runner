package language

import (
	"slices"
	"strings"

	"runner/internal/verdict"
)

// goBuildFailedMarker 는 이미지의 고정 명령(images/go/runner-go-test)이 빌드 단계(go test -c)가 0 이 아닌 코드로 끝났을 때 남기는 표식 —
// 그 스크립트의 marker 와 같은 자리다(다른 언어와 같은 자리). 표식이 있고 결과 파일이 없을 때에만 build_failed(명세 §27).
const goBuildFailedMarker = ScratchDirectory + "/build-failed"

// goResultPath 는 go test -json 의 이벤트 줄을 쓰는 자리 — 고정 명령의 result 와 짝이다.
const goResultPath = ScratchDirectory + "/result.json"

// golang 은 Go(go test -c 로 빌드 · vet 뒤 go test -json)의 설정(명세 12-23 덧붙임 · §26). 이름 golang 은 예약어 go 를 피한 것이다.
// 환경 변수는 이미지의 ENV 와 합쳐지므로(컨테이너의 것이 이긴다) Go 의 동작을 바꾸는 값은 이미지에 기대지 않고 여기에 전부 적는다.
// 격리는 다른 언어와 같고 작업 자리의 noexec 만 없다 — go test 는 테스트 바이너리를 작업 자리($WORK = TMPDIR 아래)에 만들어 실행한다
// (noexec 면 fork/exec permission denied — 실측).
var golang = Settings{
	Name:          Go,
	ImageVariable: "RUNNER_IMAGE_GO",
	// 고정 명령 — 이미지 안의 스크립트. 구운 빌드 캐시를 작업 자리에 링크로 펼치고, 빌드 단계(실행하지 않음) 뒤 테스트 단계의 이벤트를 goResultPath 에 쓴다.
	Command: []string{"runner-go-test"},
	Environment: []string{
		"PATH=/usr/local/go/bin:/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin",
		"LANG=C.UTF-8",
		"HOME=" + ScratchDirectory,
		"TMPDIR=" + ScratchDirectory,
		"GOCACHE=" + ScratchDirectory + "/gocache", // 고정 명령이 이미지의 /opt/go-cache 를 링크로 펼친 자리
		"GOTOOLCHAIN=local", "GOPROXY=off", "GOFLAGS=", "GOWORK=off", "GOENV=off",
		"GOTELEMETRY=off", "GOSUMDB=off", "CGO_ENABLED=0",
	},
	ResultPath:        goResultPath,
	ReadResult:        verdict.ParseGoTestJSON,
	BuildFailedMarker: goBuildFailedMarker,
	// go test 는 패키지 하나라도 실패하면 1 로 끝난다 — 결과에 없는 실패(TestMain 의 os.Exit · 부모를 죽임)를 잡는 그물로 켠다.
	ExitCodeLowers:           true,
	RunsWorkspaceExecutables: true,
	Notice: "통과는 결과 파일(go test -json)의 테스트 이름이 기대 목록과 정확히 같고 전부 통과이며 테스트 도구가 실패 없이 끝났을 때만이다. " +
		"러너는 정직한 풀이와 실수를 가르고, 도구가 저절로 줍는 파일(*_test.go · go.work · vendor · 문제의 것이 아닌 go.mod)과 실행 중에 테스트 파일을 고치는 길을 막는다. " +
		"테스트와 풀이가 한 테스트 바이너리에서 도는 한, 테스트 도구가 읽는 꼴의 줄(--- PASS 등)을 지어 찍고 끝내거나 결과 파일을 직접 쓰거나 돌릴 테스트를 고르는 코드는 막지 못한다.",
	RejectedPaths: goRejectedPaths,
}

// goRejectedPaths 는 files 가운데 Go 의 규칙에 걸리는 경로(설계 p7-5a I8 — 검사기 check_notes.py 의 rejected_by_go_runner 와 같은 규칙).
// 마지막 조각이 _test.go 로 끝남 · go.work · go.work.sum 이거나 폴더 조각 하나가 vendor 이면 테스트 파일과 같은 경로여도 거절한다.
// 마지막 조각이 go.mod 이면 tests 에 같은 경로가 없을 때만 거절한다(같은 경로면 문제의 것으로 덮어쓴다 — 하위 go.mod 는 따로 된 모듈이라
// 그 아래가 ./... 에서 조용히 빠지고, 문제가 루트 go.mod 를 두지 않았으면 제출이 모듈 설정을 정하게 된다).
func goRejectedPaths(files, tests []string) []string {
	var rejected []string
	for _, path := range files {
		if isRejectedByGo(path) || (lastSegmentOf(path) == "go.mod" && !slices.Contains(tests, path)) {
			rejected = append(rejected, path)
		}
	}
	return rejected
}

// isRejectedByGo: 마지막 조각이 _test.go 로 끝남(대소문자 그대로) · go.work · go.work.sum · 폴더 조각(마지막 조각을 뺀 것) 하나가 vendor.
// vendor 라는 이름의 파일은 Go 가 보지 않으므로 받는다.
func isRejectedByGo(path string) bool {
	segments := strings.Split(path, "/")
	lastSegment := segments[len(segments)-1]
	if strings.HasSuffix(lastSegment, "_test.go") || lastSegment == "go.work" || lastSegment == "go.work.sum" {
		return true
	}
	return slices.Contains(segments[:len(segments)-1], "vendor")
}

func lastSegmentOf(path string) string {
	return path[strings.LastIndex(path, "/")+1:]
}
