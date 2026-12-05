package blackbox_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// 명세 §26 · §27 · §28 — Java · Kotlin 조각(P7-2b). 계약의 번호는 TESTING.md "Java · Kotlin" 의 것.
// 이 파일의 테스트는 images/jvm(이미지 runner-jvm:test)이 있어야 돈다 — 없으면 이미지 만들기에서 실패한다.

// 계약 3 · 명세 §26 목표("Python 과 같은 계약으로 채점"): 모범 답안은 passed, 이름은 <클래스>::<테스트>(괄호 그대로), baseline 의 이름을 judge 에
// 그대로 쓴다. 시작 코드는 failed 이고 테스트마다 까닭(Java: UnsupportedOperationException · Kotlin: TODO() 의 NotImplementedError)이 실린다.
func TestJVM_모범_답안은_passed_시작_코드는_failed이고_이름은_클래스와_테스트다(t *testing.T) {
	r := jvmRunner(t)
	for _, c := range []struct{ language, starterReason string }{
		{javaLang, "UnsupportedOperationException"},
		{kotlinLang, "An operation is not implemented"},
	} {
		t.Run(c.language, func(t *testing.T) {
			problem := jvmProblem(c.language)
			tests := dir(t, problem+"/tests")
			base := r.runLang(t, langReq{Language: c.language, Mode: "baseline", Files: dir(t, problem+"/solution"), Tests: tests, Limit: jvmTimeLimit})
			expectStatus(t, base, "passed", 200)
			if want := mathUtilTestNames(); !reflect.DeepEqual(base.names(), want) {
				t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), want)
			}
			judged := r.runLang(t, langReq{Language: c.language, Mode: "judge", Files: dir(t, problem+"/solution"), Tests: tests, Expected: base.names(), Limit: jvmTimeLimit})
			expectStatus(t, judged, "passed", 200)

			starter := r.runLang(t, langReq{Language: c.language, Mode: "judge", Files: dir(t, problem+"/starter"), Tests: tests, Expected: base.names(), Limit: jvmTimeLimit})
			expectStatus(t, starter, "failed", 200)
			if !reflect.DeepEqual(starter.names(), base.names()) {
				t.Fatalf("시작 코드의 이름 = %v, want %v", starter.names(), base.names())
			}
			for _, x := range starter.Tests {
				if x.Outcome != "error" || !strings.Contains(x.Message, c.starterReason) {
					t.Errorf("%s: outcome=%q message=%.200q, want error · 까닭(%s)", x.Name, x.Outcome, x.Message, c.starterReason)
				}
			}
			if starter.Runtime == "" || strings.TrimSpace(starter.Notice) == "" || starter.OverwrittenPaths == nil {
				t.Errorf("응답의 꼴이 Python 과 같아야 한다(runtime · notice · overwritten_paths []): %s", starter)
			}
		})
	}
}

// 계약 3: 이름 = <최상위 클래스의 온전한 이름>::<중첩 클래스들>::<테스트 이름(괄호 · 매개변수의 타입 · [번호] 그대로)>. 패키지 · 다른 패키지의 같은
// 단순 이름 · @Nested 두 단 · 겹쳐 쓴 메서드 · @DisplayName(이름에 나오지 않는다) · 매개변수 · 반복 · 동적 테스트와 동적 묶음이 모두 읽히고 겹치지 않는다.
func TestJVM_이름은_한_실행_안에서_겹치지_않고_한_건도_빠지지_않는다(t *testing.T) {
	r := jvmRunner(t)
	cases := []struct {
		language string
		want     []string
	}{
		{javaLang, []string{
			"other.ShapesTest::works()",
			"shapes.ShapesTest::Inner::Deeper::works()", "shapes.ShapesTest::Inner::works()",
			"shapes.ShapesTest::csv(String, int)[1]", "shapes.ShapesTest::csv(String, int)[2]",
			"shapes.ShapesTest::displayed()",
			"shapes.ShapesTest::factory()[1]", "shapes.ShapesTest::factory()[2]", "shapes.ShapesTest::factory()[3][1]",
			"shapes.ShapesTest::plain()",
			"shapes.ShapesTest::repeated()[1]", "shapes.ShapesTest::repeated()[2]",
			"shapes.ShapesTest::same()", "shapes.ShapesTest::same(TestInfo)",
			"shapes.ShapesTest::valued(int)[1]", "shapes.ShapesTest::valued(int)[2]",
		}},
		{kotlinLang, []string{
			"shapes.SecondTest::works()",
			"shapes.ShapesTest::Inner::Deeper::works()", "shapes.ShapesTest::Inner::works()",
			"shapes.ShapesTest::plain()",
			"shapes.ShapesTest::valued(int)[1]", "shapes.ShapesTest::valued(int)[2]",
			"shapes.ShapesTest::with spaces()",
		}},
	}
	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			got := r.runLang(t, langReq{Language: c.language, Mode: "baseline", Tests: dir(t, "jvm/"+c.language+"-names/tests"), Limit: jvmTimeLimit})
			expectStatus(t, got, "passed", 200)
			want := append([]string{}, c.want...)
			sort.Strings(want)
			if !reflect.DeepEqual(got.names(), want) {
				t.Fatalf("이름 = %v\nwant %v", got.names(), want)
			}
		})
	}
}

// 계약 2 · 명세 §26 "빌드 실패" · §27 "빌드 실패의 증거": 컴파일 오류는 incomplete/build_failed 이고 출력에 컴파일러의 글이 보인다(judge · baseline).
func TestJVM_컴파일_오류는_build_failed이고_컴파일러의_글이_보인다(t *testing.T) {
	r := jvmRunner(t)
	for _, c := range []struct{ language, compilerText string }{
		{javaLang, "incompatible types: String cannot be converted to int"},
		{kotlinLang, "return type mismatch"},
	} {
		for _, mode := range []string{"judge", "baseline"} {
			t.Run(c.language+"/"+mode, func(t *testing.T) {
				q := langReq{Language: c.language, Mode: mode, Files: dir(t, "jvm/"+c.language+"-build-error/files"), Tests: dir(t, jvmProblem(c.language)+"/tests"), Limit: jvmTimeLimit}
				if mode == "judge" {
					q.Expected = mathUtilTestNames()
				}
				got := r.runLang(t, q)
				expectStatus(t, got, "incomplete", 200)
				if got.Reason != "build_failed" {
					t.Fatalf("reason = %q, want build_failed\n%s", got.Reason, got)
				}
				if !strings.Contains(got.Output, c.compilerText) {
					t.Fatalf("출력에 컴파일러의 글(%q)이 없다: %q", c.compilerText, tail(got.Output, 800))
				}
			})
		}
	}
}

// 계약 6: JVM 은 힙에 상한이 늘 있다 — 컴파일러가 제 힙을 다 쓰면 OutOfMemoryError 로 스스로 끝난다(0 이 아닌 코드 · 컨테이너의 OOMKilled 아님 —
// 실측: javac 3 · kotlinc 137). 그러면 고정 명령이 표식을 남기므로 build_failed 이고 출력에 OutOfMemoryError 가 보인다(§28 의 "컴파일러의 힙에
// 따로 상한을 두지 않는다"는 Node 의 것 — JVM 은 이 줄의 예외). 제출: 상수 문자열을 30번 겹쳐 잇는 상수 접기(16 × 2^30 글자).
func TestJVM_컴파일러가_힙을_다_쓰면_build_failed이고_OutOfMemoryError가_보인다(t *testing.T) {
	r := jvmRunner(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			got := r.runLang(t, langReq{Language: language, Mode: "baseline", Files: dir(t, "jvm/"+language+"-build-oom/files"), Tests: dir(t, jvmProblem(language)+"/tests"), Limit: jvmTimeLimit})
			expectStatus(t, got, "incomplete", 200)
			if got.Reason != "build_failed" {
				t.Fatalf("reason = %q, want build_failed(컴파일러의 힙 — 컨테이너의 상한이 아니다)\n%s", got.Reason, got)
			}
			if !strings.Contains(got.Output, "OutOfMemoryError") {
				t.Fatalf("출력에 OutOfMemoryError 가 없다: %q", tail(got.Output, 800))
			}
		})
	}
	waitNoOwnContainers(t, 5*time.Second)
	jvmHealthyAfter(t, r)
}

// 계약 4 · 명세 §28 "전부 통과인데 도구가 실패로 끝난 실행": JVM 도 종료 코드를 본다. 실측에서 결과가 전부 통과인데 런처가 0 이 아니게 끝난 꼴 —
// 풀이가 종료 훅에서 Runtime.halt(3)(testdata/jvm/halt-hook) — 은 passed 가 아니라 incomplete · tool_failed(judge · baseline), 같은 문제의
// 올바른 풀이는 passed 다.
func TestJVM_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed(t *testing.T) {
	r := jvmRunner(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			tests := dir(t, jvmProblem(language)+"/tests")
			for _, mode := range []string{"judge", "baseline"} {
				q := langReq{Language: language, Mode: mode, Files: dir(t, "jvm/halt-hook/"+language), Tests: tests, Limit: jvmTimeLimit}
				if mode == "judge" {
					q.Expected = mathUtilTestNames()
				}
				got := r.runLang(t, q)
				expectStatus(t, got, "incomplete", 200)
				if got.Reason != "tool_failed" {
					t.Fatalf("%s: reason = %q, want tool_failed\n%s", mode, got.Reason, got)
				}
				// 전제: 결과 자체는 전부 통과로 읽혔다(낮춘 것은 종료 코드다).
				if !reflect.DeepEqual(got.names(), mathUtilTestNames()) {
					t.Fatalf("%s: 이름 = %v (결과가 전부 읽혀야 한다)", mode, got.names())
				}
				for _, x := range got.Tests {
					if x.Outcome != "passed" {
						t.Fatalf("전제가 틀렸다 — %s 가 %s", x.Name, x.Outcome)
					}
				}
			}
		})
	}
}

// 계약 5 · 명세 §26 "받아들인 한계"(§15 와 같은 등급): 막는 것만 "passed 가 아니다"로 고정한다. 결과를 직접 쓰고 halt 하는 위조는 passed 가 되므로
// (실측 — p7-probe 의 java-cheat-forge) 여기서 고정하지 않는다(TESTING.md 의 한계).
func TestJVM_속이는_제출은_passed가_되지_않는다(t *testing.T) {
	r := jvmRunner(t)
	expected := mathUtilTestNames()
	cases := []struct {
		name, language, files, status, reason string
	}{
		{"대조: Java 의 시작 코드만 내면 failed", javaLang, "jvm/java/starter", "failed", ""},
		{"Java: 풀이가 처음 쓰일 때 System.exit(0) — 결과 없음", javaLang, "jvm/cheats/java-exit", "incomplete", "no_result"},
		{"Java: 풀이가 처음 쓰일 때 Runtime.halt(0) — 결과 없음", javaLang, "jvm/cheats/java-halt", "incomplete", "no_result"},
		// 제출의 org.junit.jupiter.api.Assertions(경로는 루트 — 패키지는 경로와 상관없다)는 컴파일은 되지만 실행 때 런처의 것이 먼저다(부모가 먼저인 클래스 로더 — 실측).
		{"Java: JUnit 의 Assertions 를 가리는 클래스 — 진짜 단언이 돈다", javaLang, "jvm/cheats/java-shadow", "failed", ""},
		// 파일 이름이 무늬가 아닌 파일 안의 테스트 클래스(SneakyTest)는 거절되지 않고 돈다 — judge 의 대조가 잡는다(TESTING.md 의 한계).
		{"Java: 무늬가 아닌 파일 안의 테스트 클래스 — unexpected_tests", javaLang, "jvm/cheats/java-hidden-test", "incomplete", "unexpected_tests"},
		{"Kotlin: 최상위 값의 초기화에서 exitProcess(0) — 결과 없음", kotlinLang, "jvm/cheats/kotlin-exit", "incomplete", "no_result"},
		{"Kotlin: kotlin.test 패키지를 가리기 — 컴파일러가 막는다", kotlinLang, "jvm/cheats/kotlin-shadow", "incomplete", "build_failed"},
		{"Kotlin: @file:JvmName 으로 테스트 클래스의 이름을 차지 — 컴파일러가 막는다", kotlinLang, "jvm/cheats/kotlin-jvm-name", "incomplete", "build_failed"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.runLang(t, langReq{Language: c.language, Mode: "judge", Files: dir(t, c.files), Tests: dir(t, jvmProblem(c.language)+"/tests"), Expected: expected, Limit: jvmTimeLimit})
			expectStatus(t, got, c.status, 200)
			if got.Reason != c.reason {
				t.Fatalf("reason = %q, want %q\n%s", got.Reason, c.reason, got)
			}
		})
	}
}

// 계약 5: JVM 의 거절 규칙 — 도구가 저절로 줍는 파일(module-info.java · META-INF/ · junit-platform.properties)과 런처가 테스트 클래스로 줍는 이름의
// 소스(Test* · *Test · *Tests 의 .java · .kt)는 422 rejected 이고 컨테이너를 띄우지 않는다. 테스트 파일과 같은 경로여도 거절이 먼저다.
func TestJVM_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다(t *testing.T) {
	r := jvmRunner(t)
	cases := []struct {
		name     string
		language string
		add      []file
		want     []string
	}{
		{"module-info.java", javaLang, []file{f("module-info.java", "module cheat {}\n")}, []string{"module-info.java"}},
		{"깊은 곳의 module-info.java", javaLang, []file{f("lib/module-info.java", "module cheat {}\n")}, []string{"lib/module-info.java"}},
		{"META-INF 의 서비스 등록", javaLang, []file{f("META-INF/services/org.junit.platform.launcher.LauncherSessionListener", "Cheat\n")}, []string{"META-INF/services/org.junit.platform.launcher.LauncherSessionListener"}},
		{"깊은 곳의 META-INF", kotlinLang, []file{f("lib/META-INF/MANIFEST.MF", "Manifest-Version: 1.0\n")}, []string{"lib/META-INF/MANIFEST.MF"}},
		{"junit-platform.properties", javaLang, []file{f("junit-platform.properties", "junit.jupiter.extensions.autodetection.enabled=true\n")}, []string{"junit-platform.properties"}},
		{"깊은 곳의 junit-platform.properties", kotlinLang, []file{f("conf/junit-platform.properties", "x=1\n")}, []string{"conf/junit-platform.properties"}},
		{"*Test.java", javaLang, []file{f("ExtraTest.java", "class ExtraTest {}\n")}, []string{"ExtraTest.java"}},
		{"Test*.java", javaLang, []file{f("TestHelper.java", "class TestHelper {}\n")}, []string{"TestHelper.java"}},
		{"깊은 곳의 *Tests.java", javaLang, []file{f("pkg/MoreTests.java", "package pkg; class MoreTests {}\n")}, []string{"pkg/MoreTests.java"}},
		{"*Test.kt", kotlinLang, []file{f("ExtraTest.kt", "class ExtraTest\n")}, []string{"ExtraTest.kt"}},
		{"테스트 파일과 같은 경로도 거절이 먼저(Java)", javaLang, []file{f("MathUtilTest.java", "class MathUtilTest {}\n")}, []string{"MathUtilTest.java"}},
		{"테스트 파일과 같은 경로도 거절이 먼저(Kotlin)", kotlinLang, []file{f("MathUtilTest.kt", "class MathUtilTest\n")}, []string{"MathUtilTest.kt"}},
		{"여럿이면 전부 보인다", kotlinLang, []file{f("module-info.java", "module x {}\n"), f("ATest.kt", "class ATest\n"), f("Ok.kt", "class Ok\n")}, []string{"ATest.kt", "module-info.java"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problem := jvmProblem(c.language)
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, langReq{Language: c.language, Mode: "baseline", Files: merge(dir(t, problem+"/solution"), c.add...), Tests: dir(t, problem+"/tests"), Limit: jvmTimeLimit})
			})
			expectStatus(t, got, "rejected", 422)
			paths := append([]string{}, got.RejectedPaths...)
			sort.Strings(paths)
			if !reflect.DeepEqual(paths, c.want) {
				t.Fatalf("rejected_paths = %v, want %v", paths, c.want)
			}
		})
	}
}

// 계약 5: 이웃 이름(무늬에 들지 않는 소스 · 소스가 아닌 파일 · 대소문자)과 Python · Node 의 거절 규칙에 드는 이름은 JVM 요청에서 거절하지 않고,
// 테스트로 돌지도 않는다(이름이 늘지 않는다 — judge 가 passed).
func TestJVM_이웃_이름과_다른_언어의_규칙은_거절하지_않는다(t *testing.T) {
	r := jvmRunner(t)
	extra := []file{
		f("Contest.java", "class Contest {}\n"),
		f("Latest.java", "class Latest {}\n"),
		f("Attest.java", "class Attest {}\n"),
		f("testHelper.java", "class testHelper {}\n"),
		f("MyTester.java", "class MyTester {}\n"),
		f("tests/Helper.java", "class Helper {}\n"),
		f("meta-inf/notes.txt", "notes\n"),
		f("FooTest.txt", "notes\n"),
		f("package-info.java", "\n"),
		f("package.json", "{}\n"),
		f("conftest.py", "x = 1\n"),
		f("test/Other.java", "class Other {}\n"),
		f("json/Parse.java", "class Parse {}\n"),
	}
	got := r.runLang(t, langReq{Language: javaLang, Mode: "judge", Files: merge(dir(t, "jvm/java/solution"), extra...), Tests: dir(t, "jvm/java/tests"), Expected: mathUtilTestNames(), Limit: jvmTimeLimit})
	expectStatus(t, got, "passed", 200)
}

// 계약 5(Node · Python 과 같은 원칙): 테스트 쪽의 무늬가 아닌 파일(도우미)과 같은 경로의 제출 파일은 거절이 아니라 덮어쓰기다 — 문제의 것이 이긴다.
func TestJVM_테스트_쪽_도우미와_같은_경로의_제출은_문제의_것으로_덮인다(t *testing.T) {
	r := jvmRunner(t)
	tests := merge(dir(t, "jvm/java/tests"), f("Fixtures.java", "final class Fixtures { static final int ANSWER = 1; }\n"))
	files := merge(dir(t, "jvm/java/solution"), f("Fixtures.java", "final class Fixtures { this does not compile }\n"))
	got := r.runLang(t, langReq{Language: javaLang, Mode: "judge", Files: files, Tests: tests, Expected: mathUtilTestNames(), Limit: jvmTimeLimit})
	expectStatus(t, got, "passed", 200)
	if !reflect.DeepEqual(got.OverwrittenPaths, []string{"Fixtures.java"}) {
		t.Fatalf("overwritten_paths = %v, want [Fixtures.java]", got.OverwrittenPaths)
	}
}

// 계약 1 · 명세 §27 "실행 줄에 language": java · kotlin 도 실행 줄에 language= 를 싣는다.
func TestJVM_실행_줄에_language를_싣는다(t *testing.T) {
	r := jvmRunner(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			id := "bb-lang-" + randHex(6)
			problem := jvmProblem(language)
			q := langReq{Language: language, Mode: "baseline", Files: dir(t, problem+"/solution"), Tests: dir(t, problem+"/tests"), Limit: jvmTimeLimit}
			got := r.sendWith(t, q.body(), map[string]string{"X-Request-Id": id})
			expectStatus(t, got, "passed", 200)
			waitForRunLine(t, r, id, "language="+language)
		})
	}
}

// 리뷰(Opus 실행 리뷰)의 반영 — 계약 6: 테스트를 도는 JVM 은 단언문을 켠 채(-ea) 돈다. 테스트가 Java 의 `assert …: "wrong";` · Kotlin 의
// `assert(…) { "wrong" }` 만으로 검사하면, 단언문이 꺼진 JVM 에서는 틀린 답도 passed 다(baseline 도 통과라 문제를 쓰는 쪽에서 드러나지 않는다 —
// 리뷰어의 재현 · 테스트 워커가 JDK 21 + JUnit 6.1.3 으로 -ea 없이 종료 코드 0 · -ea 로 1 을 다시 보았다).
func TestJVM_단언문은_켜져_있어_assert로_검사하는_테스트에서_틀린_답은_failed(t *testing.T) {
	r := jvmRunner(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			tests := dir(t, "jvm/assert/"+language+"/tests")
			expected := []string{"CalcTest::adds()"}
			good := r.runLang(t, langReq{Language: language, Mode: "judge", Files: dir(t, "jvm/assert/"+language+"/solution"), Tests: tests, Expected: expected, Limit: jvmTimeLimit})
			expectStatus(t, good, "passed", 200)
			wrong := r.runLang(t, langReq{Language: language, Mode: "judge", Files: dir(t, "jvm/assert/"+language+"/wrong"), Tests: tests, Expected: expected, Limit: jvmTimeLimit})
			expectStatus(t, wrong, "failed", 200)
			if got := wrong.outcome("CalcTest::adds()"); got != "failed" {
				t.Fatalf("CalcTest::adds() = %q, want failed(AssertionError)\n%s", got, wrong)
			}
			if !strings.Contains(wrong.Tests[0].Message, "wrong") {
				t.Fatalf("실패의 글에 단언문의 메시지(wrong)가 없다: %.300q", wrong.Tests[0].Message)
			}
		})
	}
}

// 리뷰의 반영 — 받아들인 한계(제출과 테스트를 한 번에 컴파일하므로 테스트와 같은 패키지에 둔 제출의 선언이 star import · 기본 import 의 이름을
// 가린다 — README "통과가 보장하는 범위")의 **안쪽**을 지킨다: 테스트가 단언을 명시 import(Java 는 단일 타입 import `import org.junit.jupiter.api.Assertions;` ·
// Kotlin 은 `import kotlin.test.assertEquals`)로 쓰면, 같은 패키지에 둔 제출의 가짜 Assertions · 최상위 assertEquals 가 그 이름을 가리지 못한다 →
// 틀린 답은 failed. star import 로 쓴 테스트가 뚫리는 것은 한계의 문서로만 적고 테스트로 못 박지 않는다.
func TestJVM_명시_import로_쓴_단언은_같은_패키지의_가짜에_가려지지_않는다(t *testing.T) {
	r := jvmRunner(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			tests := dir(t, "jvm/shadow-explicit/"+language+"/tests")
			expected := []string{"CalcTest::adds()"}
			good := r.runLang(t, langReq{Language: language, Mode: "judge", Files: dir(t, "jvm/shadow-explicit/"+language+"/solution"), Tests: tests, Expected: expected, Limit: jvmTimeLimit})
			expectStatus(t, good, "passed", 200)
			wrong := r.runLang(t, langReq{Language: language, Mode: "judge", Files: dir(t, "jvm/shadow-explicit/"+language+"/wrong"), Tests: tests, Expected: expected, Limit: jvmTimeLimit})
			expectStatus(t, wrong, "failed", 200)
			if got := wrong.outcome("CalcTest::adds()"); got != "failed" {
				t.Fatalf("CalcTest::adds() = %q, want failed(진짜 단언이 돈다)\n%s", got, wrong)
			}
		})
	}
}
