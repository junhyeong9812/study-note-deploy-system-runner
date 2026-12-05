package language

import (
	"slices"
	"strings"

	"runner/internal/verdict"
)

// jvmBuildFailedMarker 는 이미지의 고정 명령(images/jvm/runner-jvm-test)이 컴파일이 0 이 아닌 코드로 끝났을 때 남기는 표식 —
// 그 스크립트의 marker 와 같은 자리다(Node 와 같은 자리). 표식이 있고 결과 파일이 없을 때에만 build_failed(명세 §27).
// 컴파일러가 제 힙을 다 써 OutOfMemoryError 로 스스로 끝난 것도 표식이 남는다(컨테이너의 상한에 걸린 것은 OOMKilled — memory_exceeded).
const jvmBuildFailedMarker = ScratchDirectory + "/build-failed"

// jvmResultPath 는 JUnit 의 독립 실행 런처가 옛 꼴 XML 을 쓰는 자리 — 고정 명령의 --reports-dir 와 짝이다.
const jvmResultPath = ScratchDirectory + "/reports/TEST-junit-jupiter.xml"

// jvm 은 Java · Kotlin(javac · kotlinc + JUnit 의 독립 실행 런처)의 설정 — java 와 kotlin 이 이미지(RUNNER_IMAGE_JVM)와 고정 명령을 함께 쓰고,
// 인자가 컴파일러를 고른다(명세 §26 "Java · Kotlin"). JVM 옵션(C1 · java.io.tmpdir · kotlinc 의 힙)은 이미지의 고정 명령이 정한다.
// 격리는 Python · Node 와 같다(작업 자리 noexec 포함 — 명세 §28).
func jvm(name string) Settings {
	return Settings{
		Name:          name,
		ImageVariable: "RUNNER_IMAGE_JVM",
		// 고정 명령 — 이미지 안의 스크립트(인자는 컴파일러를 고른다: java 면 javac · kotlin 이면 kotlinc). 컴파일한 뒤 런처가
		// 컴파일한 클래스의 자리만 훑어 Jupiter 테스트를 돌리고 옛 꼴 XML 을 jvmResultPath 에 쓴다.
		Command: []string{"runner-jvm-test", name},
		Environment: []string{
			"PATH=/usr/local/bin:/usr/local/sbin:/usr/sbin:/usr/bin:/sbin:/bin",
			"LANG=C.UTF-8",
			"HOME=" + ScratchDirectory,
			"TMPDIR=" + ScratchDirectory,
		},
		ResultPath:        jvmResultPath,
		ReadResult:        verdict.ParseJVMJUnit,
		BuildFailedMarker: jvmBuildFailedMarker,
		// 묶음의 실패는 테스트의 error 로 결과에 실리지만(실측), 결과에 없는 실패(예: 종료 훅의 Runtime.halt(3))를 잡는 그물로 켠다.
		ExitCodeLowers: true,
		Notice: "통과는 결과 파일(JUnit XML)의 테스트 이름이 기대 목록과 정확히 같고 전부 통과이며 테스트 도구가 실패 없이 끝났을 때만이다. " +
			"러너는 정직한 풀이와 실수를 가르고, 도구가 저절로 줍는 파일(테스트 클래스 이름의 소스 · module-info.java · META-INF · junit-platform.properties)과 실행 중에 테스트 파일을 고치는 길을 막는다. " +
			"테스트와 풀이가 한 번에 컴파일되고 한 JVM 에서 도는 한, 테스트와 같은 패키지에 둔 선언으로 star import · 기본 import 의 이름을 가리거나 결과 파일을 직접 쓰고 JVM 을 끝내는 코드는 막지 못한다.",
		RejectedPaths: jvmRejectedPaths,
	}
}

// jvmRejectedPaths 는 files 가운데 JVM 의 규칙에 걸리는 경로(TESTING.md "Java · Kotlin" 의 거절). 테스트 파일과 같은 경로여도 거절한다 —
// 런처 · 컴파일러가 저절로 읽는 파일과 런처가 테스트 클래스로 줍는 이름의 소스는 제출이 두지 못한다. java · kotlin 이 함께 쓴다.
func jvmRejectedPaths(files, _ []string) []string {
	var rejected []string
	for _, path := range files {
		if isRejectedByJVM(path) {
			rejected = append(rejected, path)
		}
	}
	return rejected
}

// isRejectedByJVM: 조각 하나가 META-INF · 마지막 조각이 module-info.java · junit-platform.properties(어느 깊이든) ·
// 마지막 조각이 .java · .kt 이고 확장자를 뗀 이름이 Test 로 시작하거나 Test · Tests 로 끝나는 것(JUnit 의 기본 클래스 이름 무늬 — 대소문자 그대로).
// 파일 이름만 본다 — 파일 안의 클래스 이름은 보지 않는다(README 의 한계).
func isRejectedByJVM(path string) bool {
	segments := strings.Split(path, "/")
	lastSegment := segments[len(segments)-1]
	if slices.Contains(segments, "META-INF") || lastSegment == "module-info.java" || lastSegment == "junit-platform.properties" {
		return true
	}
	stem, isJava := strings.CutSuffix(lastSegment, ".java")
	if !isJava {
		var isKotlin bool
		if stem, isKotlin = strings.CutSuffix(lastSegment, ".kt"); !isKotlin {
			return false
		}
	}
	return strings.HasPrefix(stem, "Test") || strings.HasSuffix(stem, "Test") || strings.HasSuffix(stem, "Tests")
}
