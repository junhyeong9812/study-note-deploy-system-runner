// 구현 전에는 컴파일되지 않는다 — jvm_junit_test.go 머리의 설명과 같다.
package jvmcontract

import (
	"strings"
	"testing"

	"runner/internal/language"
	"runner/internal/verdict"
)

// 명세 §27 "빌드 실패의 증거" · §28 "종료 코드로 낮추기" — Java · Kotlin 의 언어 설정으로(이 표는 설정의 값 · 읽는 법 · Conclude 를 함께 본다).
//
// 정한 것(TESTING.md "Java · Kotlin"):
//   - java · kotlin 의 언어 설정은 "종료 코드를 본다"가 참이다. 실측(2026-12-05): 묶음의 실패(@BeforeAll · @AfterAll · 생성자 · static 초기화 ·
//     @TestFactory 가 던짐 · 발견의 치명적 문제)는 모두 테스트의 error 로 결과에 실렸고, 결과가 전부 통과인데 런처가 0 이 아니게 끝난 것은
//     종료 훅에서 Runtime.halt(3) 을 부른 꼴 하나였다(jvm-shutdown-halt.xml) — 결과에 없는 실패를 종료 코드가 잡는 그물로 켠다.
//   - 빌드 실패의 표식은 고정 명령이 남긴다(자리는 언어 설정의 BuildFailedMarker — Node 와 같은 /work/tmp/build-failed). 표식이 있고 결과 파일이
//     없을 때만 build_failed. 컴파일러가 제 힙을 다 써 OutOfMemoryError 로 스스로 끝난 것도 표식이 남으므로 build_failed(컨테이너의 상한에
//     걸려 죽은 것은 OOMKilled 이므로 memory_exceeded — 차례가 앞선다).

func settingsOf(t *testing.T, name string) language.Settings {
	t.Helper()
	settings, ok := language.Lookup(name)
	if !ok {
		t.Fatalf("language.Lookup(%q) 가 모른다고 한다", name)
	}
	return settings
}

var mathUtilNames = []string{
	"MathUtilTest::clampInside()", "MathUtilTest::clampLow()", "MathUtilTest::clampHigh()",
	"MathUtilTest::evensEmpty()", "MathUtilTest::evensMixed()", "MathUtilTest::evensNegative()",
}

func TestConclude_JVM의_끝의_차례(t *testing.T) {
	solution := readFixture(t, "jvm-kotlin-solution.xml")
	starter := readFixture(t, "jvm-java-starter.xml")
	halted := readFixture(t, "jvm-shutdown-halt.xml")
	for _, name := range []string{"java", "kotlin"} {
		settings := settingsOf(t, name)
		cases := []struct {
			label          string
			ending         verdict.Ending
			expected       []string
			status, reason string
		}{
			{"전부 통과 · 종료 코드 0 — passed", verdict.Ending{Result: solution, ExitCode: 0}, mathUtilNames, verdict.StatusPassed, ""},
			{"전부 통과 · baseline — passed", verdict.Ending{Result: solution, ExitCode: 0}, nil, verdict.StatusPassed, ""},
			{"전부 통과인데 종료 코드 3(종료 훅의 halt — 실측) — tool_failed", verdict.Ending{Result: halted, ExitCode: 3}, []string{"ScenarioTest::ok()"}, verdict.StatusIncomplete, verdict.ReasonToolFailed},
			{"전부 통과인데 종료 코드 1 — baseline 도 tool_failed", verdict.Ending{Result: solution, ExitCode: 1}, nil, verdict.StatusIncomplete, verdict.ReasonToolFailed},
			{"종료 코드를 모름(-1) — tool_failed", verdict.Ending{Result: solution, ExitCode: -1}, mathUtilNames, verdict.StatusIncomplete, verdict.ReasonToolFailed},
			{"실패가 있으면 종료 코드 1 이어도 failed", verdict.Ending{Result: starter, ExitCode: 1}, mathUtilNames, verdict.StatusFailed, ""},
			{"컴파일 실패(표식 · 결과 파일 없음) — build_failed", verdict.Ending{BuildFailed: true, ExitCode: 1}, mathUtilNames, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
			{"컴파일러가 힙을 다 씀(표식 · 종료 코드 3 · OOMKilled 아님) — build_failed", verdict.Ending{BuildFailed: true, ExitCode: 3}, nil, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
			{"컴파일 도중 컨테이너의 상한(OOMKilled) — memory_exceeded", verdict.Ending{OOMKilled: true, BuildFailed: true, ExitCode: 137}, nil, verdict.StatusMemoryExceeded, ""},
			{"컴파일 도중 시간 초과 — timeout", verdict.Ending{TimedOut: true, BuildFailed: true, ExitCode: 137}, nil, verdict.StatusTimeout, ""},
			{"테스트 단계의 힙 OutOfMemoryError(런처가 결과 없이 1 로 끝남 — 실측) — no_result", verdict.Ending{ExitCode: 1}, mathUtilNames, verdict.StatusIncomplete, verdict.ReasonNoResult},
			{"System.exit(0)(결과 없이 0 으로 끝남 — 실측) — no_result", verdict.Ending{ExitCode: 0}, mathUtilNames, verdict.StatusIncomplete, verdict.ReasonNoResult},
		}
		for _, testCase := range cases {
			t.Run(name+"/"+testCase.label, func(t *testing.T) {
				ending := testCase.ending
				ending.ExitCodeLowers = settings.ExitCodeLowers
				status, reason, _ := verdict.Conclude(ending, settings.ReadResult, testCase.expected)
				if status != testCase.status || reason != testCase.reason {
					t.Fatalf("Conclude = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
				}
			})
		}
	}
}

// 언어 설정의 읽는 법이 JVM 의 이름 꼴이다(Node · Python 의 읽는 법이 아니다) — 같은 결과를 세 언어 설정으로 읽어 이름을 견준다.
func TestLookup_JVM의_읽는_법은_클래스의_이름_꼴(t *testing.T) {
	document := readFixture(t, "jvm-afterall-nested.xml")
	for _, name := range []string{"java", "kotlin"} {
		results, err := settingsOf(t, name).ReadResult(document)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(results) != 1 || results[0].Name != "ScenarioTest::Inner::ok()" {
			t.Fatalf("%s 로 읽은 이름 = %v, want [ScenarioTest::Inner::ok()]", name, results)
		}
	}
	python, err := settingsOf(t, "python").ReadResult(document)
	if err != nil || len(python) != 1 || python[0].Name != "ScenarioTest$Inner::ok()" {
		t.Fatalf("대조 — Python 의 읽는 법은 그대로(classname::name): %v %v", python, err)
	}
}

// 언어 설정의 값(§26 "언어 설정 한 덩어리"): 빌드 단계가 있으니 표식의 자리가 있고, 결과 · 표식은 작업 자리(/work/tmp) 안이며,
// 환경 변수는 고정 목록(HOME · TMPDIR 은 /work/tmp — Node 와 같다)이고 호스트의 값 · 러너의 설정을 싣지 않는다.
func TestLookup_JVM_언어_설정의_값(t *testing.T) {
	for _, name := range []string{"java", "kotlin"} {
		t.Run(name, func(t *testing.T) {
			settings := settingsOf(t, name)
			if settings.Name != name {
				t.Errorf("Name = %q", settings.Name)
			}
			if settings.BuildFailedMarker != "/work/tmp/build-failed" {
				t.Errorf("BuildFailedMarker = %q, want /work/tmp/build-failed (빌드 단계가 있는 언어 — 비면 build_failed 가 나지 않는다)", settings.BuildFailedMarker)
			}
			if !strings.HasPrefix(settings.ResultPath, "/work/tmp/") || !strings.HasSuffix(settings.ResultPath, ".xml") {
				t.Errorf("ResultPath = %q, want /work/tmp/ 아래의 XML", settings.ResultPath)
			}
			if len(settings.Command) == 0 || strings.TrimSpace(settings.Notice) == "" || settings.RejectedPaths == nil || settings.ReadResult == nil {
				t.Errorf("빈 칸이 있다: command=%v notice=%q", settings.Command, settings.Notice)
			}
			environment := strings.Join(settings.Environment, "\n")
			for _, want := range []string{"HOME=/work/tmp", "TMPDIR=/work/tmp"} {
				if !strings.Contains(environment, want) {
					t.Errorf("Environment 에 %s 가 없다: %v", want, settings.Environment)
				}
			}
			if strings.Contains(environment, "RUNNER_") {
				t.Errorf("Environment 에 러너의 설정이 샌다: %v", settings.Environment)
			}
		})
	}
}
