package verdict

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func results(pairs ...string) []TestResult {
	var list []TestResult
	for index := 0; index+1 < len(pairs); index += 2 {
		list = append(list, TestResult{Name: pairs[index], Outcome: pairs[index+1]})
	}
	return list
}

// 판정의 표는 위에서부터 본다(TESTING.md "판정").
func TestJudge_표를_위에서부터_본다(t *testing.T) {
	cases := []struct {
		name           string
		results        []TestResult
		expected       []string
		status, reason string
	}{
		{"0개", nil, nil, StatusIncomplete, ReasonNoTests},
		{"같은 이름 두 번(실패가 있어도)", results("a::x", "failed", "a::x", "passed"), nil, StatusIncomplete, ReasonDuplicateTests},
		{"빠진 이름(실패가 있어도)", results("a::x", "failed"), []string{"a::x", "a::y"}, StatusIncomplete, ReasonMissingTests},
		{"남는 이름", results("a::x", "passed", "a::y", "passed"), []string{"a::x"}, StatusIncomplete, ReasonUnexpectedTests},
		{"실패", results("a::x", "failed", "a::y", "skipped"), []string{"a::x", "a::y"}, StatusFailed, ""},
		{"오류", results("a::x", "error"), nil, StatusFailed, ""},
		{"건너뜀", results("a::x", "passed", "a::y", "skipped"), nil, StatusIncomplete, ReasonSkipped},
		{"전부 통과 — judge", results("a::x", "passed", "a::y", "passed"), []string{"a::y", "a::x"}, StatusPassed, ""},
		{"전부 통과 — baseline", results("a::x", "passed"), nil, StatusPassed, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			status, reason := Judge(testCase.results, testCase.expected)
			if status != testCase.status || reason != testCase.reason {
				t.Fatalf("Judge = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
			}
		})
	}
}

func TestParseJUnit_이름은_classname과_name이고_결과를_가른다(t *testing.T) {
	document := `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="pytest">
<testcase classname="test_m.TestK" name="test_b" time="0.25" />
<testcase classname="test_m" name="test_f" time="0.01"><failure message="assert 1 == 2">detail</failure></testcase>
<testcase classname="test_m" name="test_e" time="0"><error message="fixture broke" /></testcase>
<testcase classname="test_m" name="test_s" time="0"><skipped message="nope" /></testcase>
</testsuite></testsuites>`
	got, err := ParseJUnit([]byte(document))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ name, outcome string }{
		{"test_m.TestK::test_b", OutcomePassed}, {"test_m::test_f", OutcomeFailed},
		{"test_m::test_e", OutcomeError}, {"test_m::test_s", OutcomeSkipped},
	}
	if len(got) != len(want) {
		t.Fatalf("%d개, want %d개", len(got), len(want))
	}
	for index, expected := range want {
		if got[index].Name != expected.name || got[index].Outcome != expected.outcome {
			t.Errorf("[%d] = %s %s, want %s %s", index, got[index].Name, got[index].Outcome, expected.name, expected.outcome)
		}
	}
	if got[0].DurationSeconds != 0.25 || !strings.Contains(got[1].Message, "assert 1 == 2") || !strings.Contains(got[1].Message, "detail") {
		t.Errorf("시간 · 메시지: %+v", got[:2])
	}
}

func TestParseJUnit_깨진_XML은_오류(t *testing.T) {
	for _, document := range []string{"", "<testsuites><testsuite><testcase classname='a' name='b'>", "<html></html>"} {
		if _, err := ParseJUnit([]byte(document)); err == nil {
			t.Errorf("%q 를 읽었다 — 깨진 결과 파일은 오류여야 한다", document)
		}
	}
}

func TestTruncateUTF8_글자를_가르지_않고_자른다(t *testing.T) {
	text := strings.Repeat("가", 2000) // 6000바이트
	got := TruncateUTF8(text, MaxMessageBytes)
	if len(got) > MaxMessageBytes || !utf8.ValidString(got) || len(got) < MaxMessageBytes-3 {
		t.Fatalf("len=%d valid=%v", len(got), utf8.ValidString(got))
	}
	if broken := TruncateUTF8("a\xffb", 10); broken != "a�b" {
		t.Fatalf("깨진 바이트: %q", broken)
	}
}
