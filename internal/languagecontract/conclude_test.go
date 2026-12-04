// 구현 전에는 컴파일되지 않는다 — node_junit_test.go 머리의 설명과 같다.
package languagecontract

import (
	"testing"

	"runner/internal/verdict"
)

// 명세 §27 "빌드 실패의 증거": 이미지의 고정 명령이 빌드 단계가 0 이 아닌 코드로 끝났을 때 단계 표식을 남기고 테스트 단계로 가지 않는다 —
// 그 표식이 있고 결과 파일이 없을 때에만 incomplete · build_failed. 표식이 없으면 지금처럼 no_result.
// 차례: 러너 오류 → 끊김 → 시간 초과 → 메모리 초과 → (정상으로 끝난 실행에서만) 빌드 실패 → 결과 읽기.
//
// 지금의 차례는 Executor.Run 안에 흩어져 있어 단위로 볼 수 없다. 그래서 "실행이 끝난 뒤의 증거 → 판정"을 순수 함수 하나로 둔다고 정했다
// (러너 오류 · 끊김은 증거를 모으기 전에 갈리므로 이 함수의 몫이 아니다):
//
//	type Ending struct {
//		TimedOut    bool   // 러너가 기한(time_limit_seconds + 준비 여유)에 끊었다
//		OOMKilled   bool   // Docker 의 State.OOMKilled
//		BuildFailed bool   // 고정 명령이 빌드 단계의 표식을 남겼다
//		Result      []byte // 꺼낸 결과 파일 — 없거나 · 일반 파일이 아니거나 · 1MiB 를 넘으면 nil
//		ExitCode    int    // 고정 명령의 종료 코드(모르면 -1)
//		ExitCodeLowers bool // 언어 설정의 칸 "종료 코드를 본다"(Node 참 · Python 거짓) — 참이면 0 이 아닌 종료 코드(모름 -1 포함)가 passed 를 낮춘다
//	}
//	func Conclude(ending Ending, parse func([]byte) ([]TestResult, error), expected []string) (status, reason string, tests []TestResult)
//	const ReasonBuildFailed = "build_failed"
//	const ReasonToolFailed = "tool_failed"
//
// §28 "전부 통과인데 도구가 실패로 끝난 실행": ExitCodeLowers 가 참이고 결과대로의 판정이 passed 인데 ExitCode 가 0 이 아니면
// incomplete · tool_failed. 종료 코드는 낮추는 데에만 쓴다 — passed 가 아닌 판정(failed · incomplete 의 다른 까닭)은 그대로이고,
// 시간 초과 · 메모리 초과 · 빌드 실패 · no_result 가 먼저다. 종료 코드를 모를 때(-1 — 엔진에서 읽지 못함)도 종료 코드를 보는 언어에서는
// 낮춘다(메인의 판정 — 통과를 확인하지 못했으면 통과가 아니다). 종료 코드를 보지 않는 언어(Python)는 -1 이어도 passed 그대로.
//
// 블랙박스(blackbox/node_judge_test.go)가 같은 차례를 실제 Docker 로 본다(타입 오류 → build_failed · 빌드 중 메모리 초과 → memory_exceeded ·
// 표식을 지어낸 제출). 빌드 도중의 시간 초과는 블랙박스로 만들 길을 찾지 못해(tsc 를 오래 붙잡는 입력은 512MiB 를 먼저 넘었다) 여기서만 본다.

const passingDocument = `<testsuites><testsuite name="pytest"><testcase classname="t" name="a"/></testsuite></testsuites>`
const failingDocument = `<testsuites><testsuite name="pytest"><testcase classname="t" name="a"><failure message="no"/></testcase></testsuite></testsuites>`

func TestConclude_끝의_차례(t *testing.T) {
	cases := []struct {
		name           string
		ending         verdict.Ending
		expected       []string
		status, reason string
	}{
		{"빌드 도중의 시간 초과는 timeout(빌드 실패로 덮지 않는다)", verdict.Ending{TimedOut: true, BuildFailed: true}, nil, verdict.StatusTimeout, ""},
		{"시간 초과가 메모리 초과보다 먼저(지금의 차례)", verdict.Ending{TimedOut: true, OOMKilled: true}, nil, verdict.StatusTimeout, ""},
		{"시간 초과는 결과 파일이 있어도 timeout", verdict.Ending{TimedOut: true, Result: []byte(passingDocument)}, nil, verdict.StatusTimeout, ""},
		{"빌드 도중의 메모리 초과는 memory_exceeded(빌드 실패로 덮지 않는다)", verdict.Ending{OOMKilled: true, BuildFailed: true}, nil, verdict.StatusMemoryExceeded, ""},
		{"메모리 초과는 결과 파일이 있어도 memory_exceeded", verdict.Ending{OOMKilled: true, Result: []byte(passingDocument)}, nil, verdict.StatusMemoryExceeded, ""},
		{"표식이 있고 결과 파일이 없으면 build_failed", verdict.Ending{BuildFailed: true}, nil, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
		{"표식이 있고 결과 파일이 없으면 build_failed — judge", verdict.Ending{BuildFailed: true}, []string{"t::a"}, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
		{"표식이 있어도 결과 파일이 있으면 결과대로(실패)", verdict.Ending{BuildFailed: true, Result: []byte(failingDocument)}, nil, verdict.StatusFailed, ""},
		{"표식이 있어도 결과 파일이 있으면 결과대로(통과)", verdict.Ending{BuildFailed: true, Result: []byte(passingDocument)}, []string{"t::a"}, verdict.StatusPassed, ""},
		{"표식도 결과 파일도 없으면 no_result(지금처럼)", verdict.Ending{}, nil, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"결과 파일이 깨졌으면 no_result", verdict.Ending{Result: []byte("<testsuites><testcase")}, nil, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"정상 — 결과대로(통과)", verdict.Ending{Result: []byte(passingDocument)}, []string{"t::a"}, verdict.StatusPassed, ""},
		{"정상 — 결과대로(빠진 이름)", verdict.Ending{Result: []byte(passingDocument)}, []string{"t::a", "t::b"}, verdict.StatusIncomplete, verdict.ReasonMissingTests},

		// §28 — 종료 코드를 보는 언어(Node)
		{"종료 코드를 보는 언어: 전부 통과인데 종료 코드 1 — judge 는 tool_failed", verdict.Ending{Result: []byte(passingDocument), ExitCode: 1, ExitCodeLowers: true}, []string{"t::a"}, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"종료 코드를 보는 언어: 전부 통과인데 종료 코드 1 — baseline 도 tool_failed", verdict.Ending{Result: []byte(passingDocument), ExitCode: 1, ExitCodeLowers: true}, nil, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"종료 코드를 보는 언어: 전부 통과 · 종료 코드 0 — passed", verdict.Ending{Result: []byte(passingDocument), ExitCode: 0, ExitCodeLowers: true}, []string{"t::a"}, verdict.StatusPassed, ""},
		{"종료 코드를 보는 언어: 실패가 섞이면 종료 코드와 상관없이 failed", verdict.Ending{Result: []byte(failingDocument), ExitCode: 1, ExitCodeLowers: true}, nil, verdict.StatusFailed, ""},
		{"종료 코드를 보는 언어: 빠진 이름은 그 까닭 그대로(낮추기만 한다)", verdict.Ending{Result: []byte(passingDocument), ExitCode: 1, ExitCodeLowers: true}, []string{"t::a", "t::b"}, verdict.StatusIncomplete, verdict.ReasonMissingTests},
		{"종료 코드를 보는 언어: 시간 초과가 먼저", verdict.Ending{TimedOut: true, Result: []byte(passingDocument), ExitCode: 137, ExitCodeLowers: true}, nil, verdict.StatusTimeout, ""},
		{"종료 코드를 보는 언어: 메모리 초과가 먼저", verdict.Ending{OOMKilled: true, Result: []byte(passingDocument), ExitCode: 137, ExitCodeLowers: true}, nil, verdict.StatusMemoryExceeded, ""},
		{"종료 코드를 보는 언어: 빌드 실패가 먼저", verdict.Ending{BuildFailed: true, ExitCode: 1, ExitCodeLowers: true}, nil, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
		{"종료 코드를 보는 언어: 결과 파일이 없으면 no_result", verdict.Ending{ExitCode: 1, ExitCodeLowers: true}, nil, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"종료 코드를 보지 않는 언어(Python): 전부 통과면 종료 코드 1 이어도 passed(지금 그대로)", verdict.Ending{Result: []byte(passingDocument), ExitCode: 1}, []string{"t::a"}, verdict.StatusPassed, ""},
		{"종료 코드를 보지 않는 언어(Python): baseline 도 passed", verdict.Ending{Result: []byte(passingDocument), ExitCode: 1}, nil, verdict.StatusPassed, ""},
		{"종료 코드를 보는 언어: 종료 코드를 모름(-1)도 낮춘다 — judge", verdict.Ending{Result: []byte(passingDocument), ExitCode: -1, ExitCodeLowers: true}, []string{"t::a"}, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"종료 코드를 보는 언어: 종료 코드를 모름(-1)도 낮춘다 — baseline", verdict.Ending{Result: []byte(passingDocument), ExitCode: -1, ExitCodeLowers: true}, nil, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"종료 코드를 보지 않는 언어(Python): 종료 코드를 몰라도(-1) passed", verdict.Ending{Result: []byte(passingDocument), ExitCode: -1}, []string{"t::a"}, verdict.StatusPassed, ""},
		{"종료 코드를 보는 언어: 종료 코드를 몰라도(-1) 실패는 failed 그대로", verdict.Ending{Result: []byte(failingDocument), ExitCode: -1, ExitCodeLowers: true}, nil, verdict.StatusFailed, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			status, reason, tests := verdict.Conclude(testCase.ending, verdict.ParseJUnit, testCase.expected)
			if status != testCase.status || reason != testCase.reason {
				t.Fatalf("Conclude = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
			}
			if status == verdict.StatusPassed || status == verdict.StatusFailed {
				if len(tests) == 0 {
					t.Fatalf("결과대로 판정했는데 테스트마다의 줄이 없다")
				}
			}
		})
	}
}

// §28 의 실측 두 꼴(node 26 의 실제 결과 — 틀린 풀이): 부모 테스트가 하위 테스트 뒤에 던짐 · describe 의 after 훅이 던짐.
// 결과에는 통과한 <testcase> 하나만 남고 node --test 는 1 로 끝났다.
func TestConclude_Node의_조용한_통과는_종료_코드로_낮춘다(t *testing.T) {
	cases := map[string]string{
		"node-silent-parent-wrong.xml": "parent.test.mjs::clamp::inside",
		"node-silent-after-wrong.xml":  "after.test.mjs::sums::empty",
	}
	for fixture, name := range cases {
		t.Run(fixture, func(t *testing.T) {
			document := readFixture(t, fixture)
			status, reason, tests := verdict.Conclude(verdict.Ending{Result: document, ExitCode: 1, ExitCodeLowers: true}, verdict.ParseNodeJUnit, []string{name})
			if status != verdict.StatusIncomplete || reason != verdict.ReasonToolFailed {
				t.Fatalf("Conclude = (%q, %q) · 읽은 것 %v, want (incomplete, tool_failed)", status, reason, tests)
			}
			// 대조: 결과만 보면 passed 다(리포터가 실패를 잃었다 — 이 줄이 빨개지면 리포터가 바뀐 것이니 픽스처를 다시 본다).
			results, err := verdict.ParseNodeJUnit(document)
			if err != nil {
				t.Fatal(err)
			}
			if status, _ := verdict.Judge(results, []string{name}); status != verdict.StatusPassed {
				t.Fatalf("전제가 틀렸다 — 결과만으로 %q", status)
			}
		})
	}
}

func TestReasonToolFailed_낱말(t *testing.T) {
	if verdict.ReasonToolFailed != "tool_failed" {
		t.Fatalf("ReasonToolFailed = %q, want tool_failed (§28)", verdict.ReasonToolFailed)
	}
}

func TestReasonBuildFailed_낱말(t *testing.T) {
	if verdict.ReasonBuildFailed != "build_failed" {
		t.Fatalf("ReasonBuildFailed = %q, want build_failed (backend · front 가 이 글자를 보인다 — §26)", verdict.ReasonBuildFailed)
	}
}
