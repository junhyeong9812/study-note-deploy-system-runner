package submission

import (
	"reflect"
	"testing"
)

// 명세 §26 "거절 규칙 — JVM: module-info.java · META-INF/ · junit-platform.properties" · P7-2b 의 계약 5.
// 이 파일은 지금 있는 Parse · RejectedPaths 만 쓴다(구현 전에도 컴파일된다 — 구현 전에는 Parse 가 java · kotlin 을 bad_language 로 낸다).
//
// 정한 것(TESTING.md "Java · Kotlin"): java 와 kotlin 은 같은 규칙을 쓴다(이미지 · 고정 명령이 하나다).
//   - 마지막 조각이 `module-info.java`(어느 깊이든 — javac 가 모듈로 컴파일한다) · `junit-platform.properties`(어느 깊이든 — 런처의 설정)
//     · 조각 하나가 `META-INF`(어느 깊이든 — 서비스 등록 · 매니페스트. 대소문자 그대로).
//   - 런처가 테스트 클래스로 줍는 이름의 소스: 마지막 조각이 `.java` · `.kt` 이고 확장자를 뗀 이름이 `Test` 로 시작하거나 `Test` · `Tests` 로 끝나는 것
//     (JUnit 의 기본 클래스 이름 무늬 `^(Test.*|.+[.$]Test.*|.*Tests?)$` 을 파일 이름에 댄 것 · 대소문자 그대로). 테스트 파일과 같은 경로여도
//     거절이 먼저다(Node 와 같다). 파일 이름만 본다 — 파일 안의 클래스 이름은 보지 않는다(TESTING.md 의 한계: 그런 클래스의 테스트는
//     judge 의 unexpected_tests 가 잡는다).
//   - 이웃 이름(`Contest.java` · `Latest.kt` · `Attest.java` · `testUtil.java` · `MyTester.java` · `TESTS.java` · 폴더 `tests/` · `meta-inf/` ·
//     `.java` · `.kt` 가 아닌 `FooTest.txt`)은 거절하지 않는다.
//   - 언어마다 제 규칙만: Python · Node 의 규칙은 JVM 요청에, JVM 의 규칙은 Python · Node 요청에 걸리지 않는다.

func TestParse_java와_kotlin을_받는다(t *testing.T) {
	for _, language := range []string{"java", "kotlin"} {
		parsed, invalid := Parse(bodyFor(t, language, []string{"MathUtil.java"}, []string{"MathUtilTest.java"}))
		if invalid != nil {
			t.Errorf("language=%q: %v, want 받음", language, invalid)
			continue
		}
		if parsed.Language != language {
			t.Errorf("language=%q: Submission.Language = %q", language, parsed.Language)
		}
	}
}

func TestRejectedPaths_JVM은_도구가_줍는_파일과_테스트_이름의_소스를_거절한다(t *testing.T) {
	tests := []string{"MathUtilTest.java", "MathUtilTest.kt", "Fixtures.java"}
	files := []string{
		"MathUtil.java",        // 괜찮다
		"MathUtil.kt",          // 〃
		"lru/LruCache.java",    // 〃
		"module-info.java",     // javac 가 모듈로 컴파일한다
		"lib/module-info.java", // 어느 깊이든
		"META-INF/services/org.junit.platform.launcher.LauncherSessionListener", // 서비스 등록
		"lib/META-INF/MANIFEST.MF",       // 어느 깊이든
		"junit-platform.properties",      // 런처의 설정
		"conf/junit-platform.properties", // 어느 깊이든
		"ExtraTest.java",                 // *Test — 런처가 테스트 클래스로 줍는 이름
		"deep/pkg/MoreTests.java",        // *Tests · 어느 깊이든
		"TestHelper.java",                // Test* — 테스트가 없어도 이름이 무늬에 든다
		"Testimony.kt",                   // Test* (Kotlin)
		"ExtraTest.kt",                   // *Test (Kotlin)
		"MathUtilTest.java",              // 테스트 파일과 같은 경로 — 거절이 먼저
		"Fixtures.java",                  // 테스트 파일과 같은 경로이지만 무늬가 아니다 — 거절하지 않는다(덮어쓰기)
		"Contest.java",                   // 이웃 — "test" 가 소문자
		"Latest.kt",                      // 〃
		"Attest.java",                    // 〃
		"testUtil.java",                  // 〃(소문자 test 로 시작)
		"MyTester.java",                  // 〃(Test 로 끝나지 않는다)
		"TESTS.java",                     // 〃(대소문자)
		"tests/Helper.java",              // 〃(폴더 이름은 보지 않는다)
		"docs/meta-inf/notes.txt",        // 〃(대소문자)
		"FooTest.txt",                    // 〃(소스가 아니다)
		"FooTest.py",                     // 〃
		"module-info.java.txt",           // 〃
		"junit-platform.properties.bak",  // 〃
		"package-info.java",              // 〃
		"package.json",                   // Node 의 규칙은 JVM 에 걸리지 않는다
		"a.test.js",                      // 〃
		"test/Helper.java",               // 〃(Node 의 test 폴더)
		"node_modules/x/index.js",        // 〃
		"conftest.py",                    // Python 의 규칙은 JVM 에 걸리지 않는다
		"json/Parse.java",                // 〃(Python 이면 표준 라이브러리 이름 json)
		"__pycache__/x.pyc",              // 〃
	}
	want := []string{
		"ExtraTest.java", "ExtraTest.kt", "META-INF/services/org.junit.platform.launcher.LauncherSessionListener", "MathUtilTest.java",
		"TestHelper.java", "Testimony.kt", "conf/junit-platform.properties", "deep/pkg/MoreTests.java", "junit-platform.properties",
		"lib/META-INF/MANIFEST.MF", "lib/module-info.java", "module-info.java",
	}
	for _, language := range []string{"java", "kotlin"} {
		t.Run(language, func(t *testing.T) {
			parsed, invalid := Parse(bodyFor(t, language, files, tests))
			if invalid != nil {
				t.Fatal(invalid)
			}
			if got := parsed.RejectedPaths(); !reflect.DeepEqual(got, want) {
				t.Fatalf("RejectedPaths = %v\nwant %v", got, want)
			}
		})
	}
}

// 특성 시험(명세 §26 "Python 은 그대로" · Node 도 그대로): Python · Node 요청에는 JVM 의 거절 규칙이 걸리지 않는다.
func TestRejectedPaths_Python과_Node에는_JVM의_규칙이_걸리지_않는다(t *testing.T) {
	files := []string{"module-info.java", "META-INF/services/x", "junit-platform.properties", "ExtraTest.java", "TestHelper.kt", "lib/MoreTests.java"}
	for _, language := range []string{"python", "javascript", "typescript"} {
		t.Run(language, func(t *testing.T) {
			parsed, invalid := Parse(bodyFor(t, language, files, []string{"mathutil.test.mjs"}))
			if invalid != nil {
				t.Fatal(invalid)
			}
			if got := parsed.RejectedPaths(); len(got) != 0 {
				t.Fatalf("RejectedPaths = %v, want [] (%s 요청에 JVM 의 규칙이 걸렸다)", got, language)
			}
		})
	}
}
