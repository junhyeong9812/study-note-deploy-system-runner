package language

import (
	"slices"
	"strings"

	"runner/internal/verdict"
)

// nodeBuildFailedMarker 는 이미지의 고정 명령(images/node/runner-node-test)이 타입 검사가 0 이 아닌 코드로 끝났을 때 남기는 표식 —
// 그 스크립트의 marker 와 같은 자리다. 표식이 있고 결과 파일이 없을 때에만 build_failed(명세 §27).
const nodeBuildFailedMarker = ScratchDirectory + "/build-failed"

// node 는 Node(내장 node:test)의 설정 — javascript 와 typescript 가 이미지(RUNNER_IMAGE_NODE)와 고정 명령을 함께 쓰고,
// typescript 만 타입 검사(tsc)를 앞에 둔다(명세 §26 "JS/TS"). 격리는 Python 과 같다(작업 자리 noexec 포함 — 명세 §28).
func node(name string) Settings {
	settings := Settings{
		Name:          name,
		ImageVariable: "RUNNER_IMAGE_NODE",
		// 고정 명령 — 이미지 안의 스크립트(인자는 단계를 고른다: typescript 면 tsc 로 타입 검사 뒤 테스트).
		// 테스트: node --test 가 실행 폴더에서 기본 무늬의 테스트 파일을 줍고 JUnit 리포터를 ResultFilePath 에 쓴다.
		Command: []string{"runner-node-test", name},
		Environment: []string{
			"PATH=/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin",
			"LANG=C.UTF-8",
			"HOME=" + ScratchDirectory,
			"TMPDIR=" + ScratchDirectory,
		},
		ResultPath: ResultFilePath,
		ReadResult: verdict.ParseNodeJUnit,
		// node 26 의 JUnit 리포터는 부모 테스트 · after 훅의 실패를 결과에 싣지 않는다 — 종료 코드에만 드러난다(명세 §28 실측).
		ExitCodeLowers: true,
		Notice: "통과는 결과 파일(JUnit XML)의 테스트 이름이 기대 목록과 정확히 같고 전부 통과이며 테스트 도구가 실패 없이 끝났을 때만이다. " +
			"러너는 정직한 풀이와 실수를 가르고, 파일로 테스트 도구를 가리는 길(테스트 파일 · package.json · tsconfig.json · node_modules)과 실행 중에 테스트 파일을 고치는 길을 막는다. " +
			"테스트와 풀이가 한 실행 안에서 도는 한, 일부러 결과를 지어내는 코드(node:assert 바꾸기 · 결과 파일을 직접 쓰고 테스트 도구를 끝내기)는 막지 못한다.",
		RejectedPaths: nodeRejectedPaths,
	}
	if name == TypeScript {
		settings.BuildFailedMarker = nodeBuildFailedMarker
	}
	return settings
}

// nodeRejectedPaths 는 files 가운데 Node 의 규칙에 걸리는 경로(명세 §28). 테스트 파일과 같은 경로여도 거절한다 —
// node --test 가 저절로 줍는 테스트 파일 · 모듈의 꼴과 찾기를 바꾸는 파일 · 빌드 설정(문제의 것)은 제출이 두지 못한다.
func nodeRejectedPaths(files, _ []string) []string {
	var rejected []string
	for _, path := range files {
		if isRejectedByNode(path) {
			rejected = append(rejected, path)
		}
	}
	return rejected
}

// isRejectedByNode: 조각 하나가 node_modules · 폴더 조각 하나가 test · 마지막 조각이 package.json · tsconfig.json 이거나
// node 26 의 기본 테스트 파일 무늬(*.test.* · *-test.* · *_test.* · test-*.* · test.* — 확장자와 상관없이 · 대소문자 그대로).
func isRejectedByNode(path string) bool {
	segments := strings.Split(path, "/")
	lastSegment := segments[len(segments)-1]
	if slices.Contains(segments, "node_modules") || slices.Contains(segments[:len(segments)-1], "test") {
		return true
	}
	if lastSegment == "package.json" || lastSegment == "tsconfig.json" {
		return true
	}
	for _, infix := range []string{".test.", "-test.", "_test."} {
		if strings.Contains(lastSegment, infix) {
			return true
		}
	}
	afterDash, startsWithTestDash := strings.CutPrefix(lastSegment, "test-")
	return (startsWithTestDash && strings.Contains(afterDash, ".")) || strings.HasPrefix(lastSegment, "test.")
}
