package submission

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"testing"
)

// 명세 §26 "언어 설정 한 덩어리 — 거절 규칙" · §27 · 지시의 계약 2 · 7.
// 이 파일은 지금 있는 Parse · RejectedPaths 만 쓴다(구현 전에도 컴파일된다).
//
// 정한 것(TESTING.md "언어를 더하는 틀"):
//   - Parse 는 언어의 이름이 러너가 아는 것(python · javascript · typescript)인지만 본다 — 대소문자 · 다른 이름(js · ts · node)은 bad_language.
//     켜지 않은 언어(RUNNER_LANGUAGES 밖)를 422 bad_language 로 내는 것은 HTTP 쪽의 일이다(블랙박스가 본다).
//   - 거절 규칙은 요청의 language 의 것만 건다. Python 의 규칙이 Node 요청에, Node 의 규칙이 Python 요청에 걸리지 않는다.
//   - Node(javascript · typescript) 의 거절(§28 — node 26 의 기본 테스트 파일 무늬 전부): 마지막 조각이 `*.test.*` · `*-test.*` · `*_test.*` ·
//     `test-*.*` · `test.*`(확장자와 상관없이 · 대소문자 그대로) 이거나 폴더 조각 하나가 `test` 인 것 + `package.json` · `tsconfig.json`(어느 깊이든)
//     · 조각 하나가 `node_modules` 인 경로(어느 깊이든). 무늬는 node 26 으로 확인했다(2026-12-04): a.test.mjs · b-test.mjs · c_test.mjs ·
//     test-d.mjs · test.mjs · test/e.mjs · sub/test/f.mjs · i.test.ts · test-h.ts 를 줍고, contest · latest · tester · my.tests ·
//     attest/ · testing/ · tests/ · Test.mjs · TEST/ 는 줍지 않는다.

func bodyFor(t *testing.T, language string, files, tests []string) []byte {
	t.Helper()
	entries := func(paths []string) []map[string]string {
		list := []map[string]string{}
		for _, path := range paths {
			list = append(list, map[string]string{"path": path, "content_base64": base64.StdEncoding.EncodeToString([]byte("export const x = 1;\n"))})
		}
		return list
	}
	encoded, err := json.Marshal(map[string]any{"mode": "baseline", "language": language, "time_limit_seconds": 5, "files": entries(files), "tests": entries(tests)})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestParse_언어의_이름은_python_javascript_typescript만(t *testing.T) {
	for _, language := range []string{"python", "javascript", "typescript"} {
		parsed, invalid := Parse(bodyFor(t, language, []string{"a.txt"}, []string{"b.txt"}))
		if invalid != nil {
			t.Errorf("language=%q: %v, want 받음", language, invalid)
			continue
		}
		if parsed.Language != language {
			t.Errorf("language=%q: Submission.Language = %q", language, parsed.Language)
		}
	}
	// P7-2b(12-05): java · kotlin 은 이제 러너가 아는 이름이다(jvm_rejection_test.go) — 이 목록에서 "java" 를 뺐다(계약이 바뀌었다).
	// P7-5a(12-23): go 도 아는 이름이다(go_rejection_test.go) — "go" 를 "cobol" 로 바꿨다.
	for _, language := range []string{"JavaScript", "TypeScript", "js", "ts", "node", "", "javascript ", "Java", "Kotlin", "jvm", "cobol"} {
		if _, invalid := Parse(bodyFor(t, language, nil, nil)); invalid == nil || invalid.Reason != ReasonBadLanguage {
			t.Errorf("language=%q: %v, want bad_language", language, invalid)
		}
	}
}

func TestRejectedPaths_Node는_테스트_파일과_패키지_설정과_빌드_설정을_거절한다(t *testing.T) {
	tests := []string{"mathutil.test.mjs", "lib/helper.mjs"}
	files := []string{
		"mathutil.mjs",                 // 괜찮다
		"extra.test.mjs",               // 도구가 저절로 줍는 테스트 파일
		"deep/inner/more.test.js",      // 어느 깊이든
		"types.test.ts",                // 확장자와 상관없이
		"weird.test.cjs",               // 〃
		"b-test.mjs",                   // *-test.*
		"c_test.js",                    // *_test.*
		"test-d.mjs",                   // test-*.*
		"test-h.ts",                    // 〃
		"test.mjs",                     // test.*
		"lib/test.js",                  // 〃(어느 깊이든)
		"test/e.mjs",                   // 폴더 조각 test
		"sub/test/f.mjs",               // 〃(어느 깊이든)
		"tester.js",                    // 이웃 — node 가 줍지 않는다
		"attest/x.js",                  // 〃
		"testing/x.js",                 // 〃
		"tests/x.js",                   // 〃
		"my.tests.mjs",                 // 〃
		"Test-y.mjs",                   // 〃(대소문자 — test-*.* 가 아니다)
		"other/TEST/g.mjs",             // 〃(대소문자 — test 폴더가 아니다)
		"latest.mjs",                   // 〃
		"contest.js",                   // 〃
		"protest-x.js",                 // 〃("-test" 로 끝나는 이름이 아니다)
		"package.json",                 // 모듈의 꼴 · imports 를 바꾼다
		"sub/package.json",             // 어느 깊이든(가장 가까운 package.json 이 그 폴더의 꼴을 정한다)
		"node_modules/assert/index.js", // 모듈 찾기를 가린다
		"lib/node_modules/x/index.js",  // 어느 깊이든
		"tsconfig.json",                // 빌드 설정은 문제(tests)의 것
		"sub/tsconfig.json",            // 어느 깊이든
		"testing.mjs",                  // ".test." 가 아니다
		"contest.mjs",                  // 〃
		"latest.json",                  // 〃
		"queue.js",                     // Python 표준 라이브러리 이름 — Python 의 규칙은 Node 에 걸리지 않는다
		"json/parse.mjs",               // 〃(Python 이면 최상위 이름 json 으로 거절)
		"os/index.mjs",                 // 〃
		"lib/other.mjs",                // 테스트 쪽 최상위 폴더 lib — Python 의 "최상위 이름 가리기"는 Node 에 걸리지 않는다
		"conftest.py",                  // Python 의 설정 파일 이름 — Node 요청에는 해가 없다
	}
	want := []string{
		"b-test.mjs", "c_test.js", "deep/inner/more.test.js", "extra.test.mjs", "lib/node_modules/x/index.js", "lib/test.js",
		"node_modules/assert/index.js", "package.json", "sub/package.json", "sub/test/f.mjs", "sub/tsconfig.json",
		"test-d.mjs", "test-h.ts", "test.mjs", "test/e.mjs", "tsconfig.json", "types.test.ts", "weird.test.cjs",
	}
	for _, language := range []string{"javascript", "typescript"} {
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

// 특성 시험(명세 §26 "Python 은 그대로"): Python 요청에는 Node 의 거절 규칙이 걸리지 않는다 — 지금 받는 것은 그대로 받는다.
func TestRejectedPaths_Python에는_Node의_규칙이_걸리지_않는다(t *testing.T) {
	files := []string{"solution.py", "package.json", "web/package.json", "web/app.test.js", "tsconfig.json", "assets/node_modules/x/index.js", "spec/test/data.txt", "web/test-d.mjs"}
	parsed, invalid := Parse(bodyFor(t, "python", files, []string{"test_solution.py"}))
	if invalid != nil {
		t.Fatal(invalid)
	}
	if got := parsed.RejectedPaths(); len(got) != 0 {
		t.Fatalf("RejectedPaths = %v, want [] (Python 요청에 Node 의 규칙이 걸렸다)", got)
	}
}
