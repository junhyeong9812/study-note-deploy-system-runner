// Package verdict 는 결과 파일(JUnit XML · Go 의 go test -json · Rust 의 테스트마다 한 줄)을 읽어 판정한다(명세 §14 "판정" · §15 "판정의 대조" · §27 · §28 "끝의 차례").
// 통과는 결과 파일의 테스트 이름과 결과로만 정한다 — 종료 코드는 그 언어 설정이 볼 때 passed 를 낮추는 데에만 쓴다(Conclude).
package verdict

import (
	"encoding/xml"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// 계약의 낱말(TESTING.md "정한 것").
const (
	StatusPassed         = "passed"
	StatusFailed         = "failed"
	StatusIncomplete     = "incomplete"
	StatusTimeout        = "timeout"
	StatusMemoryExceeded = "memory_exceeded"
	StatusRunnerError    = "runner_error"

	ReasonNoResult        = "no_result"
	ReasonNoTests         = "no_tests"
	ReasonDuplicateTests  = "duplicate_tests"
	ReasonMissingTests    = "missing_tests"
	ReasonUnexpectedTests = "unexpected_tests"
	ReasonSkipped         = "skipped"
	ReasonBuildFailed     = "build_failed" // 고정 명령의 빌드 단계가 실패했다(명세 §26 · §27 — backend · front 가 이 글자를 보인다)
	ReasonToolFailed      = "tool_failed"  // 결과는 전부 통과인데 테스트 도구가 실패로 끝났다(명세 §28 — 종료 코드를 보는 언어만)

	OutcomePassed  = "passed"
	OutcomeFailed  = "failed"
	OutcomeError   = "error"
	OutcomeSkipped = "skipped"
)

// MaxMessageBytes 는 테스트마다의 메시지 상한(UTF-8 로 자른다).
const MaxMessageBytes = 4096

// TestResult 는 응답의 tests[] 하나.
type TestResult struct {
	Name            string  `json:"name"`
	Outcome         string  `json:"outcome"`
	Message         string  `json:"message"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// ErrUnreadable 은 결과 파일을 그 언어의 꼴(JUnit XML · go test -json · Rust 의 테스트마다 한 줄)로 읽지 못한 것(깨짐 · 잘림).
var ErrUnreadable = errors.New("결과 파일을 읽지 못했다")

type junitText struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

type junitTestCase struct {
	ClassName string     `xml:"classname,attr"`
	Name      string     `xml:"name,attr"`
	File      string     `xml:"file,attr"`
	Time      string     `xml:"time,attr"`
	Failure   *junitText `xml:"failure"`
	Error     *junitText `xml:"error"`
	Skipped   *junitText `xml:"skipped"`
}

// junitTestSuite 는 <testsuites> · <testsuite> 하나 — 둘 다 <testcase> 와 <testsuite> 를 품을 수 있다(Node 는 묶음을 중첩하고
// 최상위 테스트를 <testsuites> 바로 아래에 둔다).
type junitTestSuite struct {
	XMLName   xml.Name
	Name      string           `xml:"name,attr"`
	Failures  string           `xml:"failures,attr"`
	Errors    string           `xml:"errors,attr"`
	TestCases []junitTestCase  `xml:"testcase"`
	Suites    []junitTestSuite `xml:"testsuite"`
}

// readJUnit 은 결과 파일의 뿌리(<testsuites> 또는 <testsuite>)를 읽는다. 그 밖의 뿌리 · 깨진 XML 은 ErrUnreadable.
func readJUnit(document []byte) (junitTestSuite, error) {
	var root junitTestSuite
	if err := xml.Unmarshal(document, &root); err != nil {
		return junitTestSuite{}, ErrUnreadable
	}
	if root.XMLName.Local != "testsuites" && root.XMLName.Local != "testsuite" {
		return junitTestSuite{}, ErrUnreadable
	}
	return root, nil
}

// visitTestCases 는 suite 아래의 <testcase> 를 어느 깊이에 있든 모두 visit 에 넘긴다(명세 §27 — 읽는 쪽이 한 건도 빠뜨리지 않는다).
// 묶음마다 제 <testcase> 를 먼저, 그다음 중첩된 묶음을 차례로 본다. suitePath 는 뿌리를 뺀, 그 <testcase> 를 감싼 묶음들의 이름(바깥부터).
// 돌려주는 값은 suite 아래의 <testcase> 수.
func visitTestCases(suite junitTestSuite, suitePath []string, visit func(testCase junitTestCase, suitePath []string)) int {
	count := 0
	for _, testCase := range suite.TestCases {
		visit(testCase, suitePath)
		count++
	}
	for _, nested := range suite.Suites {
		count += visitTestCases(nested, append(suitePath[:len(suitePath):len(suitePath)], nested.Name), visit)
	}
	return count
}

// resultOf 는 <testcase> 하나를 이름 name 의 결과로 읽는다.
func resultOf(testCase junitTestCase, name string) TestResult {
	result := TestResult{Name: name, Outcome: OutcomePassed}
	switch {
	case testCase.Failure != nil:
		result.Outcome, result.Message = OutcomeFailed, messageOf(testCase.Failure)
	case testCase.Error != nil:
		result.Outcome, result.Message = OutcomeError, messageOf(testCase.Error)
	case testCase.Skipped != nil:
		result.Outcome, result.Message = OutcomeSkipped, messageOf(testCase.Skipped)
	}
	if seconds, err := strconv.ParseFloat(testCase.Time, 64); err == nil && seconds > 0 {
		result.DurationSeconds = seconds
	}
	return result
}

// ParseJUnit 은 pytest 의 JUnit XML(<testsuites><testsuite><testcase>…)을 읽는다. 루트가 <testsuite> 여도 읽고,
// <testcase> 는 어느 깊이에 있어도 읽는다. 이름 = classname + "::" + name(Python 의 이름 — 명세 §27 무변경).
func ParseJUnit(document []byte) ([]TestResult, error) {
	root, err := readJUnit(document)
	if err != nil {
		return nil, err
	}
	var results []TestResult
	var teardownErrors []bool
	visitTestCases(root, nil, func(testCase junitTestCase, _ []string) {
		results = append(results, resultOf(testCase, testCase.ClassName+"::"+testCase.Name))
		teardownErrors = append(teardownErrors, testCase.Error != nil && strings.HasPrefix(testCase.Error.Message, teardownErrorPrefix))
	})
	return mergeTeardownErrors(results, teardownErrors), nil
}

// nodeSourcePrefix 는 Node 의 <testcase file="…"> 에서 떼는 실행 폴더(execution 의 /work/src — 고정 명령이 그곳에서 돈다).
const nodeSourcePrefix = "/work/src/"

// ErrFailedSuiteWithoutTests 는 실패한 묶음(failures · errors 가 0 이 아님 · Go 는 패키지의 fail) 아래에 테스트가 하나도 없는 결과 —
// 무엇이 실패했는지 읽을 수 없으므로 결과 파일을 읽지 못한 것으로 본다(incomplete · no_result — 명세 §27).
var ErrFailedSuiteWithoutTests = errors.New("실패한 묶음에 testcase 가 없다")

// ParseNodeJUnit 은 Node(node:test)의 JUnit 리포터가 낸 결과를 읽는다(명세 §27 · §28). 이름 =
// <테스트 파일의 경로(file 속성에서 실행 폴더를 뗀 것)>::<감싼 describe 들(바깥부터)>::<test>. classname 은 쓰지 않는다
// (최상위는 늘 "test" · 중첩은 점으로 이어 describe 이름의 점과 가를 수 없다). pytest 의 teardown 합치기는 하지 않는다.
func ParseNodeJUnit(document []byte) ([]TestResult, error) {
	root, err := readJUnit(document)
	if err != nil {
		return nil, err
	}
	if failedSuiteWithoutTests(root) {
		return nil, ErrFailedSuiteWithoutTests
	}
	results := []TestResult{}
	visitTestCases(root, nil, func(testCase junitTestCase, suitePath []string) {
		parts := append([]string{strings.TrimPrefix(testCase.File, nodeSourcePrefix)}, suitePath...)
		results = append(results, resultOf(testCase, strings.Join(append(parts, testCase.Name), "::")))
	})
	return results, nil
}

// ParseJVMJUnit 은 JUnit 의 독립 실행 런처가 낸 옛 꼴 XML 을 읽는다(Java · Kotlin — TESTING.md "Java · Kotlin"). 이름 =
// <최상위 테스트 클래스의 온전한 이름>::<중첩 클래스들(바깥부터)>::<name 그대로> — classname 을 "$" 로 갈라 "::" 로 잇는다.
// name 의 괄호 · 매개변수의 타입 · [번호] 는 떼지 않는다(떼면 겹쳐 쓴 테스트 메서드가 겹친다). 겹치는 이름은 합치지 않는다(Judge 가 duplicate_tests).
// 단순화: 최상위 클래스의 이름에 "$" 가 들면 중첩 클래스처럼 읽힌다(옛 꼴 XML 에 중첩을 가르는 다른 표지가 없다) — README 의 한계로 적었다.
func ParseJVMJUnit(document []byte) ([]TestResult, error) {
	root, err := readJUnit(document)
	if err != nil {
		return nil, err
	}
	results := []TestResult{}
	visitTestCases(root, nil, func(testCase junitTestCase, _ []string) {
		parts := append(strings.Split(testCase.ClassName, "$"), testCase.Name)
		results = append(results, resultOf(testCase, strings.Join(parts, "::")))
	})
	return results, nil
}

// failedSuiteWithoutTests 는 suite 와 그 아래의 묶음 가운데 실패했는데 아래에 <testcase> 가 하나도 없는 것이 있는가.
func failedSuiteWithoutTests(suite junitTestSuite) bool {
	for _, nested := range suite.Suites {
		failed := (nested.Failures != "" && nested.Failures != "0") || (nested.Errors != "" && nested.Errors != "0")
		if failed && visitTestCases(nested, nil, func(junitTestCase, []string) {}) == 0 {
			return true
		}
		if failedSuiteWithoutTests(nested) {
			return true
		}
	}
	return false
}

// teardownErrorPrefix 는 pytest 가 fixture 정리의 실패를 따로 쓰는 <error> 의 message 머리.
const teardownErrorPrefix = "failed on teardown"

// mergeTeardownErrors 는 같은 이름이 정확히 둘이고 그 하나만 teardown 오류(<error message="failed on teardown …">)일 때
// 둘을 그 테스트의 한 줄로 합친다 — outcome 은 error(통과가 아니다 · 명세 §16). pytest 는 본문이 실패한 테스트의 정리가
// 실패하면 같은 이름의 항목을 하나 더 쓴다. 그 밖의 중복은 그대로 둬 Judge 가 duplicate_tests 로 본다.
func mergeTeardownErrors(results []TestResult, teardownErrors []bool) []TestResult {
	positions := map[string][]int{}
	for index, result := range results {
		positions[result.Name] = append(positions[result.Name], index)
	}
	merged := make([]TestResult, 0, len(results))
	for index, result := range results {
		pair := positions[result.Name]
		if len(pair) != 2 || teardownErrors[pair[0]] == teardownErrors[pair[1]] {
			merged = append(merged, result)
			continue
		}
		if index == pair[1] {
			continue // 앞 줄에 합쳤다
		}
		body, teardown := results[pair[0]], results[pair[1]]
		if teardownErrors[pair[0]] {
			body, teardown = teardown, body
		}
		message := teardown.Message
		if body.Message != "" {
			message = body.Message + "\n" + teardown.Message
		}
		merged = append(merged, TestResult{
			Name: result.Name, Outcome: OutcomeError, Message: TruncateUTF8(message, MaxMessageBytes),
			DurationSeconds: body.DurationSeconds + teardown.DurationSeconds,
		})
	}
	return merged
}

func messageOf(text *junitText) string {
	message := text.Message
	if text.Text != "" {
		if message != "" {
			message += "\n"
		}
		message += text.Text
	}
	return TruncateUTF8(message, MaxMessageBytes)
}

// TruncateUTF8 은 앞에서 limit 바이트까지, 글자를 가르지 않게 자른다(UTF-8 이 아닌 바이트는 U+FFFD 로 바꾼 뒤).
func TruncateUTF8(text string, limit int) string {
	text = toValidUTF8(text)
	if len(text) <= limit {
		return text
	}
	cut := limit
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}
	return text[:cut]
}

func toValidUTF8(text string) string {
	if utf8.ValidString(text) {
		return text
	}
	valid := make([]rune, 0, len(text))
	for _, character := range text {
		valid = append(valid, character) // 깨진 바이트는 range 가 U+FFFD 로 준다
	}
	return string(valid)
}

// Judge 는 결과 파일의 판정 표를 위에서부터 본다(TESTING.md "판정").
// expected 가 nil 이면 baseline(이름의 대조를 하지 않는다).
func Judge(results []TestResult, expected []string) (status, reason string) {
	if len(results) == 0 {
		return StatusIncomplete, ReasonNoTests
	}
	counts := make(map[string]int, len(results))
	for _, result := range results {
		counts[result.Name]++
		if counts[result.Name] > 1 {
			return StatusIncomplete, ReasonDuplicateTests
		}
	}
	if expected != nil {
		expectedNames := make(map[string]bool, len(expected))
		for _, name := range expected {
			expectedNames[name] = true
			if counts[name] == 0 {
				return StatusIncomplete, ReasonMissingTests
			}
		}
		for name := range counts {
			if !expectedNames[name] {
				return StatusIncomplete, ReasonUnexpectedTests
			}
		}
	}
	skipped := false
	for _, result := range results {
		switch result.Outcome {
		case OutcomeFailed, OutcomeError:
			return StatusFailed, ""
		case OutcomeSkipped:
			skipped = true
		}
	}
	if skipped {
		return StatusIncomplete, ReasonSkipped
	}
	return StatusPassed, ""
}

// Ending 은 실행이 끝난 뒤의 증거(러너 오류 · 끊김은 이것을 모으기 전에 갈린다 — execution).
type Ending struct {
	TimedOut       bool   // 러너가 기한(time_limit_seconds + 준비 여유)에 끊었다
	OOMKilled      bool   // Docker 의 State.OOMKilled
	BuildFailed    bool   // 고정 명령이 빌드 단계의 표식을 남겼다
	Result         []byte // 꺼낸 결과 파일 — 없거나 · 일반 파일이 아니거나 · 1MiB 를 넘으면 nil
	ExitCode       int    // 고정 명령의 종료 코드(모르면 -1)
	ExitCodeLowers bool   // 언어 설정의 칸 "종료 코드를 본다" — 참이면 0 이 아닌 종료 코드가 passed 를 낮춘다. 모름(-1)도 낮춘다 — 통과를 확인하지 못했으면 통과가 아니다
}

// Conclude 는 끝의 차례(명세 §27 · §28)로 판정한다: 시간 초과 → 메모리 초과 → (표식이 있고 결과 파일이 없으면) 빌드 실패 →
// 결과 파일 없음 · 읽지 못함(no_result) → 결과의 판정(Judge) → (종료 코드를 보는 언어에서 passed 인데 종료 코드가 0 이 아니면) tool_failed.
// 종료 코드는 passed 를 낮추는 데에만 쓴다 — 통과를 만들지 않는다(§13). parse 는 언어의 읽는 법 · expected 가 nil 이면 baseline.
func Conclude(ending Ending, parse func([]byte) ([]TestResult, error), expected []string) (status, reason string, tests []TestResult) {
	switch {
	case ending.TimedOut:
		return StatusTimeout, "", nil
	case ending.OOMKilled:
		return StatusMemoryExceeded, "", nil
	case ending.Result == nil && ending.BuildFailed:
		return StatusIncomplete, ReasonBuildFailed, nil
	case ending.Result == nil:
		return StatusIncomplete, ReasonNoResult, nil
	}
	tests, err := parse(ending.Result)
	if err != nil {
		return StatusIncomplete, ReasonNoResult, nil
	}
	status, reason = Judge(tests, expected)
	if status == StatusPassed && ending.ExitCodeLowers && ending.ExitCode != 0 {
		return StatusIncomplete, ReasonToolFailed, tests
	}
	return status, reason, tests
}
