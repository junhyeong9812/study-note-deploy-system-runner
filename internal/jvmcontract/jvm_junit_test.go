// 구현 전에는 컴파일되지 않는다 — 아직 없는 서명(verdict.ParseJVMJUnit · configuration.Configuration 의 ImageJVM 칸)에 기댄다.
// 그래서 internal/languagecontract(Node 의 계약 — 지금 컴파일되고 통과한다)와 따로 이 폴더에 둔다(그 테스트가 함께 컴파일에 실패하지 않게).
// 구현 워커가 맞출 서명 · 뜻은 TESTING.md "Java · Kotlin — 단위 테스트가 기대는 서명". 구현이 끝나면 각 패키지로 옮겨도 된다.
package jvmcontract

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"runner/internal/verdict"
)

// 명세 §26 "테스트 이름의 꼴 — 묶음은 클래스(JVM)" · §27 "묶음 · 그 안의 중첩 묶음들 · 테스트 이름을 :: 로 잇는다 · 화면이 묶는 것은 처음 :: 앞".
//
// 정한 것(TESTING.md "Java · Kotlin"): 이름 = <최상위 클래스의 온전한 이름>::<중첩 클래스들>::<테스트 이름>.
//   - JUnit 의 독립 실행 런처가 낸 옛 꼴 XML(TEST-junit-jupiter.xml)의 <testcase> 에서 classname 을 "$" 로 가른다 —
//     첫 조각(패키지를 포함한 최상위 클래스의 이름)이 묶음, 나머지 조각이 중첩 클래스들(바깥부터). 실측: @Nested 는 classname 이
//     "shapes.ShapesTest$Inner$Deeper" 로 나온다.
//   - <테스트 이름> = name 속성 그대로(괄호와 매개변수의 타입을 떼지 않는다): "plain()" · "same(TestInfo)" ·
//     매개변수 테스트 "valued(int)[1]" · 반복 "repeated()[2]" · 동적 테스트 "factory()[1]" · 동적 묶음 안 "factory()[3][1]".
//     @DisplayName 은 name 에 나오지 않는다(실측). 괄호를 떼면 "same()" 과 "same(TestInfo)" 가 겹친다.
//   - 실패(<failure>) · 오류(<error>) · 건너뜀(<skipped> — @Disabled · 가정 실패 · 클래스가 @Disabled)는 Node · Python 과 같은 낱말.

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return document
}

func parseJVM(t *testing.T, fixture string) []verdict.TestResult {
	t.Helper()
	results, err := verdict.ParseJVMJUnit(readFixture(t, fixture))
	if err != nil {
		t.Fatalf("%s: %v", fixture, err)
	}
	return results
}

type nameOutcome struct{ name, outcome string }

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

func messageOf(t *testing.T, results []verdict.TestResult, name string) string {
	t.Helper()
	for _, result := range results {
		if result.Name == name {
			return result.Message
		}
	}
	t.Fatalf("%s 가 결과에 없다", name)
	return ""
}

// testdata/jvm-java-shapes.xml — 런처(JUnit 6.1.3 · Jupiter 만)가 낸 실제 결과(2026-12-05 · 러너의 상한 그대로 · 이미지 후보):
// 패키지 · 같은 단순 이름의 두 패키지 · @Nested 두 단 · 겹쳐 쓴 메서드(same() · same(TestInfo)) · @DisplayName · 매개변수 테스트
// (@ValueSource · 이름을 바꾼 @CsvSource) · @RepeatedTest · @TestFactory(동적 테스트 · 동적 묶음) · @Disabled(메서드 · 클래스) ·
// 가정 실패 · 단언 실패 · 예외 · @BeforeAll 이 던짐 · @AfterAll 이 던짐.
func TestParseJVMJUnit_이름은_클래스와_중첩_클래스와_테스트를_잇는다_Java(t *testing.T) {
	got := parseJVM(t, "jvm-java-shapes.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"shapes.ShapesTest::plain()", "passed"},
		{"shapes.ShapesTest::same()", "passed"},
		{"shapes.ShapesTest::same(TestInfo)", "passed"},
		{"shapes.ShapesTest::displayed()", "passed"},
		{"shapes.ShapesTest::valued(int)[1]", "passed"},
		{"shapes.ShapesTest::valued(int)[2]", "passed"},
		{"shapes.ShapesTest::csv(String, int)[1]", "passed"},
		{"shapes.ShapesTest::csv(String, int)[2]", "passed"},
		{"shapes.ShapesTest::repeated()[1]", "passed"},
		{"shapes.ShapesTest::repeated()[2]", "passed"},
		{"shapes.ShapesTest::factory()[1]", "passed"},
		{"shapes.ShapesTest::factory()[2]", "passed"},
		{"shapes.ShapesTest::factory()[3][1]", "passed"},
		{"shapes.ShapesTest::disabled()", "skipped"},
		{"shapes.ShapesTest::aborted()", "skipped"},
		{"shapes.ShapesTest::fails()", "failed"},
		{"shapes.ShapesTest::errors()", "error"},
		{"shapes.ShapesTest::Inner::works()", "passed"},
		{"shapes.ShapesTest::Inner::Deeper::works()", "passed"},
		{"other.ShapesTest::works()", "passed"},
		{"DisabledClassTest::one()", "skipped"},
		{"BeforeAllFailsTest::first()", "error"},
		{"BeforeAllFailsTest::second()", "error"},
		{"AfterAllFailsTest::only()", "error"},
		{"DollarTest::works()", "passed"},
	})
	if status, _ := verdict.Judge(got, nil); status != verdict.StatusFailed {
		t.Fatalf("Judge = %q, want failed", status)
	}
	// 실패 · 오류 · 건너뜀의 글(단언의 메시지 · 예외의 메시지 · @Disabled 의 까닭)이 실린다.
	for name, want := range map[string]string{
		"shapes.ShapesTest::fails()":        "one is not two ==> expected: <1> but was: <2>",
		"shapes.ShapesTest::errors()":       "boom",
		"BeforeAllFailsTest::first()":       "before all broke",
		"AfterAllFailsTest::only()":         "after all broke", // @AfterAll 의 실패는 그 클래스의 테스트에 붙는다(실측 — 조용히 사라지지 않는다)
		"shapes.ShapesTest::disabled()":     "not now",
		"shapes.ShapesTest::aborted()":      "Assumption failed: assumption",
		"DisabledClassTest::one()":          "whole class",
		"shapes.ShapesTest::Inner::works()": "",
	} {
		message := messageOf(t, got, name)
		if want == "" {
			if message != "" {
				t.Errorf("%s: 통과한 테스트의 message = %.200q, want 빔", name, message)
			}
			continue
		}
		if !strings.Contains(message, want) || len(message) > verdict.MaxMessageBytes {
			t.Errorf("%s: message = %.300q, want %q 를 담고 4KiB 이하", name, message, want)
		}
	}
	timed := 0
	for _, result := range got {
		if result.DurationSeconds < 0 {
			t.Errorf("%s: duration_seconds = %v", result.Name, result.DurationSeconds)
		}
		if result.DurationSeconds > 0 {
			timed++
		}
	}
	if timed == 0 {
		t.Fatalf("time 속성을 하나도 읽지 않았다(실측 결과에 0 이 아닌 time 이 여럿 있다)")
	}
}

// testdata/jvm-kotlin-shapes.xml — 같은 런처 · kotlinc 2.5.0 이 컴파일한 Kotlin 테스트(kotlin.test.Test · 백틱 이름 · inner class 의 @Nested ·
// @Ignore(kotlin.test) · @Disabled · 매개변수 · 동적 테스트 · 한 파일의 두 클래스).
func TestParseJVMJUnit_이름은_클래스와_중첩_클래스와_테스트를_잇는다_Kotlin(t *testing.T) {
	got := parseJVM(t, "jvm-kotlin-shapes.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"shapes.ShapesTest::plain()", "passed"},
		{"shapes.ShapesTest::with spaces and symbols()", "passed"},
		{"shapes.ShapesTest::displayed()", "passed"},
		{"shapes.ShapesTest::valued(int)[1]", "passed"},
		{"shapes.ShapesTest::valued(int)[2]", "passed"},
		{"shapes.ShapesTest::factory()[1]", "passed"},
		{"shapes.ShapesTest::factory()[2]", "passed"},
		{"shapes.ShapesTest::ignored()", "skipped"},
		{"shapes.ShapesTest::disabled()", "skipped"},
		{"shapes.ShapesTest::fails()", "failed"},
		{"shapes.ShapesTest::errors()", "error"},
		{"shapes.ShapesTest::Inner::works()", "passed"},
		{"shapes.ShapesTest::Inner::Deeper::works()", "passed"},
		{"shapes.SecondTest::works()", "passed"},
	})
	if !strings.Contains(messageOf(t, got, "shapes.ShapesTest::fails()"), "one is not two") {
		t.Errorf("Kotlin 의 단언 메시지가 없다: %.300q", messageOf(t, got, "shapes.ShapesTest::fails()"))
	}
	if !strings.Contains(messageOf(t, got, "shapes.ShapesTest::errors()"), "boom") {
		t.Errorf("Kotlin 의 error(\"boom\") 글이 없다: %.300q", messageOf(t, got, "shapes.ShapesTest::errors()"))
	}
}

// 명세 §27 "화면이 묶는 것은 처음 :: 앞" — JVM 은 최상위 테스트 클래스(패키지 포함)다. 중첩 클래스는 그 묶음 안에 든다.
func TestParseJVMJUnit_처음_구분자_앞은_최상위_테스트_클래스다(t *testing.T) {
	groups := map[string]bool{}
	for _, result := range parseJVM(t, "jvm-java-shapes.xml") {
		group, _, found := strings.Cut(result.Name, "::")
		if !found {
			t.Fatalf("%q 에 :: 가 없다", result.Name)
		}
		groups[group] = true
	}
	var got []string
	for group := range groups {
		got = append(got, group)
	}
	sort.Strings(got)
	want := []string{"AfterAllFailsTest", "BeforeAllFailsTest", "DisabledClassTest", "DollarTest", "other.ShapesTest", "shapes.ShapesTest"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("묶음 = %v, want %v ($ 앞의 최상위 클래스 — 중첩 클래스는 따로 묶이지 않는다)", got, want)
	}
}

// 시작 코드(UnsupportedOperationException 을 던진다 — 메시지 없는 예외): 여섯 모두 error 이고 글에 예외의 이름이 든다(본문의 스택에서).
func TestParseJVMJUnit_메시지_없는_예외도_글에_예외의_이름이_든다(t *testing.T) {
	got := parseJVM(t, "jvm-java-starter.xml")
	if len(got) != 6 {
		t.Fatalf("%d개, want 6", len(got))
	}
	for _, result := range got {
		if !strings.HasPrefix(result.Name, "MathUtilTest::") || !strings.HasSuffix(result.Name, "()") {
			t.Errorf("이름 = %q, want MathUtilTest::<메서드>()", result.Name)
		}
		if result.Outcome != verdict.OutcomeError || !strings.Contains(result.Message, "UnsupportedOperationException") {
			t.Errorf("%s: outcome=%q message=%.200q, want error · UnsupportedOperationException", result.Name, result.Outcome, result.Message)
		}
	}
	if status, _ := verdict.Judge(got, nil); status != verdict.StatusFailed {
		t.Fatalf("Judge = %q, want failed", status)
	}
}

func TestParseJVMJUnit_Kotlin의_모범_답안은_passed(t *testing.T) {
	got := parseJVM(t, "jvm-kotlin-solution.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"MathUtilTest::clampInside()", "passed"}, {"MathUtilTest::clampLow()", "passed"}, {"MathUtilTest::clampHigh()", "passed"},
		{"MathUtilTest::evensEmpty()", "passed"}, {"MathUtilTest::evensMixed()", "passed"}, {"MathUtilTest::evensNegative()", "passed"},
	})
	if status, reason := verdict.Judge(got, nil); status != verdict.StatusPassed {
		t.Fatalf("Judge = (%q, %q), want passed", status, reason)
	}
}

// 명세 §27 "한 실행 안에서 이름이 겹치지 않아야 한다" — 겹칠 수 있는 꼴은 읽는 쪽이 가리지 않고 duplicate_tests 로 드러낸다(조용히 하나로 합치지 않는다).
// 실측(jvm-overload-collision.xml): 매개변수 타입의 단순 이름이 같은 두 겹쳐 쓴 메서드 same(a.Type) · same(b.Type) 는 옛 꼴 XML 에서 둘 다 "same(Type)".
func TestParseJVMJUnit_겹치는_이름은_합치지_않고_duplicate_tests(t *testing.T) {
	got := parseJVM(t, "jvm-overload-collision.xml")
	expectNameOutcomes(t, got, []nameOutcome{
		{"CollideTest::same(Type)", "passed"}, {"CollideTest::same(Type)", "passed"},
		{"Weird::Test::works()", "passed"}, // 최상위 클래스의 이름에 "$" 가 든 것(Weird$Test)은 중첩처럼 읽힌다 — TESTING.md 의 한계
	})
	if status, reason := verdict.Judge(got, nil); status != verdict.StatusIncomplete || reason != verdict.ReasonDuplicateTests {
		t.Fatalf("Judge = (%q, %q), want (incomplete, duplicate_tests)", status, reason)
	}
}

// @AfterAll(바깥 클래스)이 던지고 테스트는 @Nested 안에만 있는 꼴 · @TestFactory 가 동적 테스트를 낸 뒤에 던진 꼴 — 실측으로 둘 다 테스트의 error 로
// 실린다(묶음의 실패가 조용히 사라지지 않는다). 그래서 Node 와 달리 "결과는 통과 · 종료 코드만 실패"가 묶음의 실패에서는 생기지 않는다.
func TestParseJVMJUnit_묶음의_실패는_테스트의_error로_실린다(t *testing.T) {
	nested := parseJVM(t, "jvm-afterall-nested.xml")
	expectNameOutcomes(t, nested, []nameOutcome{{"ScenarioTest::Inner::ok()", "error"}})
	if !strings.Contains(nested[0].Message, "outer after all") {
		t.Errorf("message = %.200q", nested[0].Message)
	}
	factory := parseJVM(t, "jvm-factory-throws-late.xml")
	expectNameOutcomes(t, factory, []nameOutcome{{"ScenarioTest::ok()", "passed"}, {"ScenarioTest::factory()[1]", "error"}})
	for _, fixture := range []string{"jvm-afterall-nested.xml", "jvm-factory-throws-late.xml"} {
		if status, _ := verdict.Judge(parseJVM(t, fixture), nil); status != verdict.StatusFailed {
			t.Errorf("%s: Judge = %q, want failed", fixture, status)
		}
	}
}

// 손으로 쓴 꼴(런처가 내는 꼴의 변형): 뿌리가 <testsuites> 여도 · <testcase> 가 중첩된 묶음에 있어도 읽는다(읽는 쪽이 한 건도 빠뜨리지 않는다 — §27).
func TestParseJVMJUnit_뿌리와_깊이와_상관없이_testcase를_모두_읽는다(t *testing.T) {
	documents := map[string]string{
		"뿌리 testsuite":  `<testsuite name="JUnit Jupiter"><testcase name="a()" classname="p.ATest"/><testcase name="b()" classname="p.ATest$In"/></testsuite>`,
		"뿌리 testsuites": `<testsuites><testsuite name="JUnit Jupiter"><testcase name="a()" classname="p.ATest"/><testcase name="b()" classname="p.ATest$In"/></testsuite></testsuites>`,
		"중첩된 testsuite": `<testsuites><testsuite name="JUnit Jupiter"><testcase name="a()" classname="p.ATest"/><testsuite name="x"><testcase name="b()" classname="p.ATest$In"/></testsuite></testsuite></testsuites>`,
	}
	for label, document := range documents {
		t.Run(label, func(t *testing.T) {
			results, err := verdict.ParseJVMJUnit([]byte(document))
			if err != nil {
				t.Fatal(err)
			}
			expectNameOutcomes(t, results, []nameOutcome{{"p.ATest::a()", "passed"}, {"p.ATest::In::b()", "passed"}})
		})
	}
}

func TestParseJVMJUnit_깨진_XML은_오류(t *testing.T) {
	for _, document := range []string{"", "<testsuite><testcase name='a()' classname='X'>", "<html></html>", "not xml"} {
		if _, err := verdict.ParseJVMJUnit([]byte(document)); err == nil {
			t.Errorf("%q 를 읽었다 — 깨진 결과 파일은 오류여야 한다", document)
		}
	}
}
