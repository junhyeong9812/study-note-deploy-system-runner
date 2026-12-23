// 구현 전에는 컴파일되지 않는다 — 아직 없는 서명(verdict.ParseGoTestJSON · language.Go · Settings 의 RunsWorkspaceExecutables ·
// configuration.Configuration 의 ImageGo 칸)에 기댄다. 그래서 internal/jvmcontract 와 같은 까닭으로 이 폴더에 따로 둔다(다른 패키지의 테스트가
// 함께 컴파일에 실패하지 않게). 서명 · 뜻의 정본은 설계 p7-5a-go-design.md(2판) 3.1 (1) · (3) · (5). 구현이 끝나면 각 패키지로 옮겨도 된다.
package gocontract

import (
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"runner/internal/verdict"
)

// 설계 3.1 (5) "결과를 읽는 법" R0 ~ R15 · 불변식 I11(조용히 빠뜨리지 않고 읽지 못한 것을 통과로 두지 않는다) · I12(이름의 꼴).
// 입력 파일은 testdata/README.md — 실측한 결과 파일(설계 2판의 고정 명령 · 러너의 상한 그대로)과 그것을 자르거나 끼워 만든 것.

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func parseGo(t *testing.T, fixture string) []verdict.TestResult {
	t.Helper()
	results, err := verdict.ParseGoTestJSON(readFixture(t, fixture))
	if err != nil {
		t.Fatalf("%s: %v", fixture, err)
	}
	return results
}

type nameOutcome struct{ name, outcome string }

// expectNameOutcomes 는 이름과 결과의 짝을 차례와 상관없이(겹침은 그대로 세어) 견준다.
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

func resultNamed(t *testing.T, results []verdict.TestResult, name string) verdict.TestResult {
	t.Helper()
	for _, result := range results {
		if result.Name == name {
			return result
		}
	}
	t.Fatalf("결과에 %q 가 없다", name)
	return verdict.TestResult{}
}

// 깨지면 빨강: R6(끝 이벤트마다 결과 한 줄) · R14(상위와 하위를 모두 싣고 :: 로 잇는다)를 빼거나 바꾸면.
func TestParseGoTestJSON_상위와_하위_테스트를_모두_싣고_이름은_패키지와_조각을_잇는다(t *testing.T) {
	results := parseGo(t, "solution.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
	})
	for _, result := range results {
		if result.Message != "" {
			t.Errorf("%s: passed 의 메시지 = %q, want 빔(R7)", result.Name, result.Message)
		}
	}
}

// 깨지면 빨강: R15(파일에 나온 끝 이벤트의 차례)를 바꾸면(이름순 정렬 · 시작 이벤트의 차례 등).
func TestParseGoTestJSON_결과의_차례는_끝_이벤트가_나온_차례다(t *testing.T) {
	results := parseGo(t, "solution.jsonl")
	var names []string
	for _, result := range results {
		names = append(names, result.Name)
	}
	want := []string{
		"lru::TestCacheEvictsOldest",
		"lru::TestCacheGetMovesToNewest::capacity_one",
		"lru::TestCacheGetMovesToNewest::capacity_two",
		"lru::TestCacheGetMovesToNewest",
	}
	if strings.Join(names, "\n") != strings.Join(want, "\n") {
		t.Fatalf("차례:\n%s\nwant:\n%s", strings.Join(names, "\n"), strings.Join(want, "\n"))
	}
}

// R15 · R8: 끝이 없는 테스트는 맨 뒤에 그 run 의 차례로 — 같은 이름이 앞에서 돌고 끝났으면 그 첫 run 의 자리가 아니다.
// 입력: run A → pass A → run B → run A → 패키지 fail. 끝나지 않은 것은 B(셋째 줄) · A(넷째 줄)의 차례.
// 깨지면 빨강: 이름을 처음 본 run 의 차례로 두면 A, B 가 된다.
func TestParseGoTestJSON_끝이_없는_테스트는_그_run의_차례로_맨_뒤에(t *testing.T) {
	document := []byte(strings.Join([]string{
		`{"Action":"start","Package":"p"}`,
		`{"Action":"run","Package":"p","Test":"TestA"}`,
		`{"Action":"pass","Package":"p","Test":"TestA"}`,
		`{"Action":"run","Package":"p","Test":"TestB"}`,
		`{"Action":"run","Package":"p","Test":"TestA"}`,
		`{"Action":"fail","Package":"p"}`,
	}, "\n"))
	results, err := verdict.ParseGoTestJSON(document)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, result := range results {
		lines = append(lines, result.Name+" = "+result.Outcome)
	}
	want := []string{"p::TestA = passed", "p::TestB = error", "p::TestA = error"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("차례:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
}

// 설계 (자)-1 · I12: Go 가 준 Test 값을 / 로 가르고 조각마다 \ → \\ · : → \: 로 적어 :: 로 잇는다 — 한 실행 안에서 Go 의 이름이 다르면 러너의 이름도 다르다.
// 깨지면 빨강: R14 의 : 적기를 빼면 TestNames/a::b 와 TestNames/a/b 가 겹치고 · \ 적기를 빼면 back\slash 의 글자가 달라진다.
func TestParseGoTestJSON_테스트_이름은_되돌릴_수_있게_적어_한_실행_안에서_겹치지_않는다(t *testing.T) {
	results := parseGo(t, "names.jsonl")
	want := []string{
		`lru::TestNames`,
		`lru::TestNames::a\:\:b`,
		`lru::TestNames::a::b`,
		`lru::TestNames::a`,
		`lru::TestNames::x::y`,
		`lru::TestNames::x::y#01`,
		`lru::TestNames::x`,
		`lru::TestNames::dup`,
		`lru::TestNames::dup#01`,
		`lru::TestNames::dup#01#01`,
		`lru::TestNames::with_space`,
		`lru::TestNames::#00`,
		`lru::TestNames::탭_줄_바꿈`,
		`lru::TestNames::#01`,
		`lru::TestNames::back\\slash`,
		`lru::TestNames::colon\:end\:`,
	}
	var expected []nameOutcome
	for _, name := range want {
		expected = append(expected, nameOutcome{name, verdict.OutcomePassed})
	}
	expectNameOutcomes(t, results, expected)
	seen := map[string]bool{}
	for _, result := range results {
		if seen[result.Name] {
			t.Errorf("이름 %q 가 겹친다", result.Name)
		}
		seen[result.Name] = true
		// 화면이 묶는 것은 처음 :: 앞 = 패키지(I12).
		if group, _, _ := strings.Cut(result.Name, "::"); group != "lru" {
			t.Errorf("%q 의 처음 :: 앞 = %q, want lru(패키지)", result.Name, group)
		}
	}
}

// 지은 입력: 조각 안의 : · \ 와 Package 에 : 가 든 것(설계 8절 "import 경로에 : 가 들 수 없다는 것을 확인하지 못함" — 들어도 겹치지 않는지).
// 깨지면 빨강: R14 의 : 적기를 빼면 a:/b 와 a/:b 가 같은 이름이 되고 · \ 적기를 빼면 a\/b · a\:b 의 글자가 달라진다.
func TestParseGoTestJSON_조각_안의_콜론과_역빗금과_패키지의_콜론(t *testing.T) {
	results := parseGo(t, "names-colon-edge.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{`lru::TestE::a\:::b`, verdict.OutcomePassed},
		{`lru::TestE::a::\:b`, verdict.OutcomePassed},
		{`lru::TestE::a\\::b`, verdict.OutcomePassed},
		{`lru::TestE::a\\\:b`, verdict.OutcomePassed},
		{`lru:x::TestE`, verdict.OutcomePassed},
	})
	seen := map[string]bool{}
	for _, result := range results {
		if seen[result.Name] {
			t.Errorf("이름 %q 가 겹친다", result.Name)
		}
		seen[result.Name] = true
	}
}

// 설계 (자)-2 · R0 · R7: test2json 이 긴 줄을 약 1KiB 씩 나눠 싣는 것을 이어 붙이고(frame 줄 빼고), 결과 파일에 64KiB 를 넘는 한 줄이 있어도
// 끝까지 읽는다. 메시지는 MaxMessageBytes(4096)로 자른다.
// 깨지면 빨강: R0 을 bufio.Scanner 의 기본(줄 64KiB)으로 읽으면 TestTail 이 빠지거나 오류 · R7 에서 frame 을 빼지 않거나 이어 붙이지 않으면 TestLong 의 메시지.
func TestParseGoTestJSON_긴_줄도_끝까지_읽고_나눠_실린_출력을_이어_메시지로_싣는다(t *testing.T) {
	results := parseGo(t, "long-output.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestLong", verdict.OutcomeFailed},
		{"lru::TestTail", verdict.OutcomeFailed},
	})
	long := resultNamed(t, results, "lru::TestLong")
	if want := strings.Repeat("0123456789", 20000)[:verdict.MaxMessageBytes]; long.Message != want {
		t.Fatalf("TestLong 의 메시지(%d바이트) = %.120q…, want 테스트가 찍은 200,000바이트 줄의 앞 %d바이트", len(long.Message), long.Message, verdict.MaxMessageBytes)
	}
	tail := resultNamed(t, results, "lru::TestTail")
	if want := strings.Repeat("y", verdict.MaxMessageBytes); tail.Message != want {
		t.Fatalf("TestTail 의 메시지(%d바이트) = %.120q…, want y %d개", len(tail.Message), tail.Message, verdict.MaxMessageBytes)
	}
	// R6: Elapsed → duration_seconds.
	if tail.DurationSeconds != 0.25 {
		t.Fatalf("TestTail 의 DurationSeconds = %v, want 0.25(이벤트의 Elapsed)", tail.DurationSeconds)
	}
}

// 설계 (아) "하위 테스트가 패닉": 하위 fail · 상위 fail · 뒤의 테스트는 run 도 없다.
// 깨지면 빨강: R6 · R7(상위 테스트의 패닉 글을 그 테스트의 메시지에).
func TestParseGoTestJSON_하위_테스트의_패닉은_하위와_상위가_failed(t *testing.T) {
	results := parseGo(t, "panic.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestBefore", verdict.OutcomePassed},
		{"lru::TestParent::child", verdict.OutcomeFailed},
		{"lru::TestParent", verdict.OutcomeFailed},
	})
	parent := resultNamed(t, results, "lru::TestParent")
	if !strings.Contains(parent.Message, "index out of range") || strings.Contains(parent.Message, "--- FAIL") {
		t.Fatalf("TestParent 의 메시지에 패닉의 글이 있고 frame 줄(--- FAIL)은 없어야 한다: %.400q", parent.Message)
	}
	if status, reason := verdict.Judge(results, nil); status != verdict.StatusFailed || reason != "" {
		t.Fatalf("Judge(baseline) = (%q, %q), want (failed, \"\")", status, reason)
	}
}

// R8: run 은 있는데 끝이 없는 테스트(Go 의 -timeout 패닉 — 실측)는 error 이고, 그 결과가 그 패키지의 결과 수에 든다(패키지의 fail 이 R10 으로 버리지 않는다).
// 깨지면 빨강: R8 을 빼면 결과가 0개 → 패키지 fail 이 ErrFailedSuiteWithoutTests 로 오류이거나 결과가 비어 빨강.
func TestParseGoTestJSON_끝이_없는_테스트는_error이고_모은_출력을_싣는다(t *testing.T) {
	results := parseGo(t, "timeout.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{{"lru::TestHang", verdict.OutcomeError}})
	message := results[0].Message
	for _, want := range []string{"started hanging", "panic: test timed out after 3s", "끝을 알리는 이벤트가 없다"} {
		if !strings.Contains(message, want) {
			t.Errorf("메시지에 %q 가 없다: %.600q", want, message)
		}
	}
	if strings.Contains(message, "=== RUN") {
		t.Errorf("메시지에 frame 줄(=== RUN)이 들었다: %.300q", message)
	}
}

// R6 · R7: skip → skipped · fail → failed. 메시지는 passed 가 아닌 결과에만 싣고 frame 줄(=== RUN · --- FAIL · --- SKIP)은 뺀다.
// 실측: Go 1.27 은 t.Errorf 의 줄에 OutputType "error" 를 단다 — frame 이 아니므로 싣는다.
// 깨지면 빨강: R7 에서 frame 을 빼지 않으면 · passed 에도 메시지를 실으면 · OutputType 이 있는 줄을 모두 빼면.
func TestParseGoTestJSON_건너뜀과_실패와_메시지(t *testing.T) {
	results := parseGo(t, "skip-fail.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestPass", verdict.OutcomePassed},
		{"lru::TestSkip", verdict.OutcomeSkipped},
		{"lru::TestFail", verdict.OutcomeFailed},
	})
	if message := resultNamed(t, results, "lru::TestPass").Message; message != "" {
		t.Errorf("passed 의 메시지 = %q, want 빔(t.Log 의 줄도 싣지 않는다)", message)
	}
	skip := resultNamed(t, results, "lru::TestSkip").Message
	if !strings.Contains(skip, "not on this machine") || strings.Contains(skip, "--- SKIP") || strings.Contains(skip, "=== RUN") {
		t.Errorf("TestSkip 의 메시지 = %q, want t.Skip 의 글만(frame 줄 없이)", skip)
	}
	fail := resultNamed(t, results, "lru::TestFail").Message
	if !strings.Contains(fail, "want 1, got 2") || strings.Contains(fail, "--- FAIL") || strings.Contains(fail, "=== RUN") {
		t.Errorf("TestFail 의 메시지 = %q, want t.Errorf 의 글만(frame 줄 없이)", fail)
	}
}

// R11: 테스트 0개로 pass 한 패키지는 오류가 아니다(결과 0개 → Judge 가 no_tests). 출력의 글로 가르지 않는다.
// 깨지면 빨강: 0개 pass 를 오류로 만들면.
func TestParseGoTestJSON_테스트가_없으면_결과_0개이고_오류가_아니다(t *testing.T) {
	results := parseGo(t, "no-tests.jsonl")
	if len(results) != 0 {
		t.Fatalf("결과 %d개, want 0: %v", len(results), results)
	}
	if status, reason := verdict.Judge(results, nil); status != verdict.StatusIncomplete || reason != verdict.ReasonNoTests {
		t.Fatalf("Judge = (%q, %q), want (incomplete, no_tests)", status, reason)
	}
}

// R10 · I11 ⑤: 테스트 없이 실패한 패키지가 하나라도 있으면 다른 패키지에 결과가 있어도 ErrFailedSuiteWithoutTests(→ no_result).
// 깨지면 빨강: R10 을 실행 전체로 세면(결과가 하나라도 있으면 통과) mixed-packages 가 m/good 의 결과로 읽힌다 · R2 의 build-output 줄을 결과로 실으면.
func TestParseGoTestJSON_테스트_없이_실패한_패키지가_있으면_ErrFailedSuiteWithoutTests(t *testing.T) {
	for _, fixture := range []string{"init-panic.jsonl", "mixed-packages.jsonl", "build-fail-in-test-stage.jsonl"} {
		t.Run(fixture, func(t *testing.T) {
			results, err := verdict.ParseGoTestJSON(readFixture(t, fixture))
			if !errors.Is(err, verdict.ErrFailedSuiteWithoutTests) {
				t.Fatalf("err = %v (결과 %v), want ErrFailedSuiteWithoutTests", err, results)
			}
		})
	}
}

// R11 · 받아들인 한계 L5: 테스트 0개로 pass 한 패키지(init 의 os.Exit(0))는 그대로 두고, 다른 패키지의 결과만 싣는다(judge 의 대조가 잡는다).
// 깨지면 빨강: 0개 pass 를 오류로 만들면 · 0개 pass 패키지에 지어낸 결과를 실으면.
func TestParseGoTestJSON_테스트_0개로_pass한_패키지는_그대로_두고_다른_패키지의_결과를_싣는다(t *testing.T) {
	results := parseGo(t, "mixed-exit-zero.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{{"m/good::TestGood", verdict.OutcomePassed}})
	if status, reason := verdict.Judge(results, []string{"m/exits::TestExits", "m/good::TestGood"}); status != verdict.StatusIncomplete || reason != verdict.ReasonMissingTests {
		t.Fatalf("Judge(judge) = (%q, %q), want (incomplete, missing_tests)", status, reason)
	}
}

// R12 · R13 · R1 · R3: 읽지 못한 것을 통과로 두지 않는다 — 결과 전체를 버리고 ErrUnreadable(→ no_result).
// 깨지면 빨강: crashed-go — R12 를 빼면 m/b 의 결과로 읽힘 · no-package-end · empty — R13 을 빼면 · not-json · cut-last-line · no-action — R1 을
// 빼면(잘린 줄 · 글 줄 · Action 이 빈 줄을 건너뛰면) · no-package — R3 을 빼면.
func TestParseGoTestJSON_읽지_못한_것이_있으면_ErrUnreadable(t *testing.T) {
	for _, fixture := range []string{
		"crashed-go.jsonl", "no-package-end.jsonl", "empty.jsonl",
		"not-json.jsonl", "cut-last-line.jsonl", "no-action.jsonl", "no-package.jsonl",
	} {
		t.Run(fixture, func(t *testing.T) {
			results, err := verdict.ParseGoTestJSON(readFixture(t, fixture))
			if !errors.Is(err, verdict.ErrUnreadable) {
				t.Fatalf("err = %v (결과 %v), want ErrUnreadable", err, results)
			}
		})
	}
}

// R10(결과가 있는 패키지의 fail 은 버리지 않는다): TestMain 이 테스트 뒤 os.Exit(3) — 테스트는 모두 pass · 패키지 fail → 결과는 그대로(Conclude 가 종료 코드로 tool_failed).
// 깨지면 빨강: 결과가 있는 패키지의 fail 도 오류로 만들면.
func TestParseGoTestJSON_결과가_있는_패키지의_실패는_결과를_버리지_않는다(t *testing.T) {
	results := parseGo(t, "testmain-exit.jsonl")
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
	})
}

// R6 "같은 이름에 둘 이상 오면 모두 싣는다": 표식 바이트로 지어 찍은 --- PASS(C7)와 -test.count=2((자)-4) — 합치지 않고 그대로(Judge 가 duplicate_tests).
// 깨지면 빨강: R6 을 "마지막 것만" · "처음 것만"으로 하면.
func TestParseGoTestJSON_같은_이름의_끝이_둘이면_두_줄_그대로(t *testing.T) {
	t.Run("forged-duplicate", func(t *testing.T) {
		results := parseGo(t, "forged-duplicate.jsonl")
		expectNameOutcomes(t, results, []nameOutcome{
			{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
			{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomeFailed},
		})
		if status, reason := verdict.Judge(results, []string{"lru::TestCacheEvictsOldest", "lru::TestCacheGetMovesToNewest", "lru::TestCacheGetMovesToNewest::capacity_one", "lru::TestCacheGetMovesToNewest::capacity_two"}); status != verdict.StatusIncomplete || reason != verdict.ReasonDuplicateTests {
			t.Fatalf("Judge = (%q, %q), want (incomplete, duplicate_tests)", status, reason)
		}
	})
	t.Run("count-two", func(t *testing.T) {
		results := parseGo(t, "count-two.jsonl")
		expectNameOutcomes(t, results, []nameOutcome{
			{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
			{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomeFailed},
			{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
		})
	})
}

// R4 · R11 · I12: 패키지 둘의 결과는 패키지마다 이름이 갈리고(같은 테스트 이름이 겹치지 않는다), 테스트 파일이 없는 패키지(start · skip)는 무시한다.
// 깨지면 빨강: 이름에서 패키지를 빼면 m/a · m/b 의 TestAnswer 가 겹침 · skip 패키지를 결과로 싣거나 오류로 만들면.
func TestParseGoTestJSON_패키지가_여럿이면_패키지마다_이름이_갈리고_테스트_파일이_없는_패키지는_무시한다(t *testing.T) {
	t.Run("multi-package", func(t *testing.T) {
		expectNameOutcomes(t, parseGo(t, "multi-package.jsonl"), []nameOutcome{
			{"m/a::TestAnswer", verdict.OutcomePassed},
			{"m/a::TestOther", verdict.OutcomePassed},
			{"m/b::TestAnswer", verdict.OutcomePassed},
			{"m/b::TestOther", verdict.OutcomePassed},
		})
	})
	t.Run("no-test-files", func(t *testing.T) {
		expectNameOutcomes(t, parseGo(t, "no-test-files.jsonl"), []nameOutcome{
			{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomePassed},
			{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
		})
	})
}
