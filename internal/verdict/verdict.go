// Package verdict 는 결과 파일(JUnit XML)을 읽어 판정한다(명세 §14 "판정" · §15 "판정의 대조").
// 종료 코드는 보지 않는다 — 결과 파일의 테스트 이름과 결과만 본다.
package verdict

import (
	"encoding/xml"
	"errors"
	"strconv"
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

// ErrUnreadable 은 결과 파일을 XML 로 읽지 못한 것(깨짐).
var ErrUnreadable = errors.New("결과 파일을 JUnit XML 로 읽지 못했다")

type junitText struct {
	Message string `xml:"message,attr"`
	Text    string `xml:",chardata"`
}

type junitTestCase struct {
	ClassName string     `xml:"classname,attr"`
	Name      string     `xml:"name,attr"`
	Time      string     `xml:"time,attr"`
	Failure   *junitText `xml:"failure"`
	Error     *junitText `xml:"error"`
	Skipped   *junitText `xml:"skipped"`
}

type junitTestSuite struct {
	TestCases []junitTestCase `xml:"testcase"`
}

// ParseJUnit 은 pytest 의 JUnit XML(<testsuites><testsuite><testcase>…)을 읽는다. 루트가 <testsuite> 여도 읽는다.
// 이름 = classname + "::" + name.
func ParseJUnit(document []byte) ([]TestResult, error) {
	var root struct {
		XMLName   xml.Name
		Suites    []junitTestSuite `xml:"testsuite"`
		TestCases []junitTestCase  `xml:"testcase"`
	}
	if err := xml.Unmarshal(document, &root); err != nil {
		return nil, ErrUnreadable
	}
	var cases []junitTestCase
	switch root.XMLName.Local {
	case "testsuites":
		for _, suite := range root.Suites {
			cases = append(cases, suite.TestCases...)
		}
	case "testsuite":
		cases = root.TestCases
	default:
		return nil, ErrUnreadable
	}
	results := make([]TestResult, 0, len(cases))
	for _, testCase := range cases {
		result := TestResult{Name: testCase.ClassName + "::" + testCase.Name, Outcome: OutcomePassed}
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
		results = append(results, result)
	}
	return results, nil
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
