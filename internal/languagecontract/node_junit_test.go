// 구현 전에는 컴파일되지 않는다 — 아직 없는 서명(verdict.ParseNodeJUnit · verdict.Conclude · verdict.Ending · verdict.ReasonBuildFailed · verdict.ReasonToolFailed ·
// configuration.Configuration 의 Languages · ImageNode 칸)에 기댄다. 그래서 이 테스트들은 그 서명을 쓰는 패키지(verdict · configuration)의
// 기존 테스트와 같은 패키지에 두지 않고 이 폴더에 따로 둔다(기존 테스트가 함께 컴파일에 실패하지 않게).
// 구현 워커가 맞출 서명 · 뜻은 TESTING.md "언어를 더하는 틀 — 단위 테스트가 기대는 서명". 구현이 끝나면 각 패키지로 옮겨도 된다.
package languagecontract

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"runner/internal/verdict"
)

// 명세 §26 "테스트 이름의 꼴" · §27 "다른 언어는 한 실행 안에서 겹치지 않는 이름 — 묶음 · 그 안의 중첩 묶음들 · 테스트 이름을 :: 로 잇는다
// (Node: <파일>::<describe>…::<test>)".
//
// 정한 것: <파일> = <testcase> 의 file 속성에서 실행 폴더(/work/src/)를 뗀 상대 경로 — 요청의 tests[].path 와 같은 꼴(확장자를 붙이고
// 구분은 "/"). <describe>… = 그 <testcase> 를 감싼 <testsuite> 들의 name(바깥부터). classname 은 쓰지 않는다(최상위 테스트는 늘 "test" ·
// 중첩은 "outer.inner" 로 점을 넣어 이어 describe 이름의 점과 가를 수 없다).

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

type nameOutcome struct{ name, outcome string }

func parseNode(t *testing.T, fixture string) []verdict.TestResult {
	t.Helper()
	results, err := verdict.ParseNodeJUnit(readFixture(t, fixture))
	if err != nil {
		t.Fatalf("%s: %v", fixture, err)
	}
	return results
}

func expectNameOutcomes(t *testing.T, got []verdict.TestResult, want []nameOutcome) {
	t.Helper()
	var gotLines, wantLines []string
	for _, result := range got {
		gotLines = append(gotLines, result.Name+" = "+result.Outcome)
	}
	for _, expected := range want {
		wantLines = append(wantLines, expected.name+" = "+expected.outcome)
	}
	sort.Strings(gotLines)
	sort.Strings(wantLines)
	if strings.Join(gotLines, "\n") != strings.Join(wantLines, "\n") {
		t.Fatalf("읽은 것:\n%s\nwant:\n%s", strings.Join(gotLines, "\n"), strings.Join(wantLines, "\n"))
	}
}

// testdata/node-describe.xml — p7-probe 의 JS 모범 답안(describe 둘 · 테스트 여섯)을 node 26 의 JUnit 리포터가 낸 것.
func TestParseNodeJUnit_이름은_파일과_describe와_테스트를_잇는다(t *testing.T) {
	got := parseNode(t, "node-describe.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"mathutil.test.mjs::clamp::inside", "passed"}, {"mathutil.test.mjs::clamp::low", "passed"}, {"mathutil.test.mjs::clamp::high", "passed"},
		{"mathutil.test.mjs::sumOfEvens::empty", "passed"}, {"mathutil.test.mjs::sumOfEvens::mixed", "passed"}, {"mathutil.test.mjs::sumOfEvens::negative", "passed"},
	})
	for _, result := range got {
		if result.DurationSeconds <= 0 {
			t.Errorf("%s: duration_seconds = %v (time 속성을 읽어야 한다)", result.Name, result.DurationSeconds)
		}
	}
	if status, reason := verdict.Judge(got, nil); status != verdict.StatusPassed {
		t.Fatalf("Judge = (%q, %q), want passed", status, reason)
	}
}

// testdata/node-toplevel-nested.xml — 최상위 테스트 둘(두 파일의 같은 이름 "works")과 중첩 하나. 지금의 ParseJUnit 은 1개만 읽는다(§26 실측).
// 두 파일의 같은 이름이 duplicate_tests 가 되지 않는다.
func TestParseNodeJUnit_두_파일의_같은_이름은_겹치지_않는다(t *testing.T) {
	got := parseNode(t, "node-toplevel-nested.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"a.test.mjs::works", "passed"}, {"a.test.mjs::nested::inner", "passed"}, {"sub/b.test.mjs::works", "passed"},
	})
	if status, reason := verdict.Judge(got, nil); status != verdict.StatusPassed {
		t.Fatalf("Judge = (%q, %q), want passed (겹치는 이름이 없어야 한다)", status, reason)
	}
}

// testdata/node-names.xml — blackbox/testdata/node/js-names 를 러너의 상한 그대로(p7-tests 의 흉내 · node 26) 돌린 결과:
// 한 파일 안의 서로 다른 describe 아래 같은 이름 · 중첩된 describe 의 같은 이름 · 다른 파일의 같은 이름.
func TestParseNodeJUnit_서로_다른_describe_아래의_같은_이름은_겹치지_않는다(t *testing.T) {
	got := parseNode(t, "node-names.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"a.test.mjs::works", "passed"}, {"a.test.mjs::nested::inner", "passed"},
		{"c.test.mjs::outer::inner::works", "passed"}, {"c.test.mjs::outer::works", "passed"}, {"c.test.mjs::other::works", "passed"},
		{"sub/b.test.mjs::works", "passed"},
	})
	if status, reason := verdict.Judge(got, nil); status != verdict.StatusPassed {
		t.Fatalf("Judge = (%q, %q), want passed", status, reason)
	}
}

// testdata/node-starter.xml — 시작 코드(던진다): 여섯 모두 failed 이고 메시지에 까닭(not implemented)이 든다.
func TestParseNodeJUnit_실패의_글을_메시지에_싣는다(t *testing.T) {
	got := parseNode(t, "node-starter.xml")
	if len(got) != 6 {
		t.Fatalf("%d개, want 6", len(got))
	}
	for _, result := range got {
		if result.Outcome != verdict.OutcomeFailed {
			t.Errorf("%s: outcome = %q, want failed", result.Name, result.Outcome)
		}
		if !strings.Contains(result.Message, "not implemented") || len(result.Message) > verdict.MaxMessageBytes {
			t.Errorf("%s: message = %.200q (까닭이 들고 4KiB 이하여야 한다)", result.Name, result.Message)
		}
	}
	if status, _ := verdict.Judge(got, nil); status != verdict.StatusFailed {
		t.Fatalf("Judge = %q, want failed", status)
	}
}

// testdata/node-reporter-shapes.xml — node 26 의 리포터가 내는 꼴을 한 번에(실측 · 2026-12-04): 두 단 중첩 describe · 건너뜀(skip) ·
// 할 일(todo) · 실패 · 내용이 없는 파일 · import 에 실패한 파일 · 본문이 던진 describe · before 훅이 던진 describe.
// 파일 단위로 끝난 것(테스트 없는 파일 · import 실패)은 리포터가 파일 이름을 테스트 이름으로 쓴다 → <파일>::<파일>.
func TestParseNodeJUnit_리포터가_내는_꼴을_모두_읽는다(t *testing.T) {
	got := parseNode(t, "node-reporter-shapes.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"deep.test.mjs::outer::inner::same", "passed"},
		{"deep.test.mjs::outer::same", "passed"},
		{"deep.test.mjs::other::same", "passed"},
		{"deep.test.mjs::top", "passed"},
		{"deep.test.mjs::skipped one", "skipped"},
		{"deep.test.mjs::todo one", "skipped"},
		{"deep.test.mjs::fails", "failed"},
		{"sub/empty.test.mjs::sub/empty.test.mjs", "passed"},
		{"sub/syntax.test.mjs::sub/syntax.test.mjs", "failed"},
		{"sub/throwing.test.mjs::boom", "failed"},
		{"sub/throwing.test.mjs::hook::never", "failed"},
	})
	for _, result := range got {
		if result.Name == "deep.test.mjs::fails" && !strings.Contains(result.Message, "1 !== 2") {
			t.Errorf("실패의 글에 단언의 차이가 없다: %.300q", result.Message)
		}
		if result.Name == "sub/throwing.test.mjs::boom" && !strings.Contains(result.Message, "describe broke") {
			t.Errorf("던진 describe 의 글이 없다: %.300q", result.Message)
		}
	}
	if status, _ := verdict.Judge(got, nil); status != verdict.StatusFailed {
		t.Fatalf("Judge = %q, want failed", status)
	}
}

// 명세 §27 "묶음이 실패했는데 <testcase> 가 없는 결과(Node 의 수집 실패 등)는 incomplete".
// 판정의 자리(파서가 오류를 내어 no_result 가 되든, 판정이 incomplete 를 내든)는 구현이 고른다 — 이 테스트는 passed · failed 가 아님만 본다.
// (node 26 에서 이 꼴을 실제로 내는 길은 찾지 못했다 — 던진 describe · 훅은 <testcase> 로 나온다. 그래서 손으로 쓴 XML 이다.)
func TestParseNodeJUnit_실패한_묶음에_testcase가_없으면_incomplete(t *testing.T) {
	cases := map[string]string{
		"failures 속성": `<testsuites><testsuite name="ok"><testcase name="fine" classname="ok" file="/work/src/a.test.mjs"/></testsuite>
<testsuite name="broken" tests="0" failures="1" errors="0"></testsuite></testsuites>`,
		"errors 속성": `<testsuites><testsuite name="ok"><testcase name="fine" classname="ok" file="/work/src/a.test.mjs"/></testsuite>
<testsuite name="broken" tests="0" failures="0" errors="1"/></testsuites>`,
		"중첩된 묶음": `<testsuites><testsuite name="ok"><testcase name="fine" classname="ok" file="/work/src/a.test.mjs"/>
<testsuite name="inner" tests="0" failures="1"></testsuite></testsuite></testsuites>`,
	}
	for name, document := range cases {
		t.Run(name, func(t *testing.T) {
			results, err := verdict.ParseNodeJUnit([]byte(document))
			if err != nil {
				return // 결과 파일을 읽지 못함 → incomplete/no_result
			}
			if status, reason := verdict.Judge(results, nil); status != verdict.StatusIncomplete {
				t.Fatalf("Judge = (%q, %q) · 읽은 것 %v, want incomplete", status, reason, results)
			}
		})
	}
	// 대조: 실패가 없는 빈 묶음(테스트 없는 describe 는 node 26 에서 <testcase> 로 나오지만, 손으로 쓴 꼴로) 은 incomplete 가 아니다.
	results, err := verdict.ParseNodeJUnit([]byte(`<testsuites><testsuite name="ok"><testcase name="fine" classname="ok" file="/work/src/a.test.mjs"/></testsuite>
<testsuite name="empty" tests="0" failures="0" errors="0"></testsuite></testsuites>`))
	if err != nil {
		t.Fatal(err)
	}
	if status, reason := verdict.Judge(results, nil); status != verdict.StatusPassed {
		t.Fatalf("대조 Judge = (%q, %q), want passed", status, reason)
	}
}

func TestParseNodeJUnit_깨진_XML은_오류(t *testing.T) {
	for _, document := range []string{"", "<testsuites><testsuite><testcase name='b' file='/work/src/a.test.mjs'>", "<html></html>"} {
		if _, err := verdict.ParseNodeJUnit([]byte(document)); err == nil {
			t.Errorf("%q 를 읽었다 — 깨진 결과 파일은 오류여야 한다", document)
		}
	}
}
