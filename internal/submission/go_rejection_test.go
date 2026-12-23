package submission

import (
	"reflect"
	"testing"
)

// 설계 p7-5a-go-design.md(2판) I8 · 3.1 (1) goRejectedPaths · 5.1 I8 · Q2. 이 파일은 지금 있는 Parse · RejectedPaths · OverwrittenPaths 만 쓴다
// (구현 전에도 컴파일된다 — 구현 전에는 Parse 가 go 를 bad_language 로 낸다).
// 검사기(study-note scripts/notes/check_notes.py 의 rejected_by_go_runner — 테스트 scripts/notes/tests/test_check_notes_practice_languages.py)가
// 같은 경로 목록으로 같은 답을 내야 한다(I20) — 이 목록을 고치면 그쪽도 고친다.
//
// 규칙(Go 요청에만): files 의 경로마다
//   - 마지막 조각이 `_test.go` 로 끝남(어느 깊이든 · 대소문자 그대로)
//   - 마지막 조각이 `go.work` · `go.work.sum`
//   - 폴더 조각(마지막 조각을 뺀 것) 가운데 하나가 `vendor`
//   - 마지막 조각이 `go.mod` 이고 tests 에 같은 경로가 없음(같은 경로면 거절하지 않고 덮어쓴다 — 응답의 덮인 경로)
// 테스트 파일과 같은 경로여도 앞의 셋은 거절이 먼저다.

// 깨지면 빨강: language 의 표에 go 를 넣지 않으면(bad_language).
func TestParse_go를_받는다(t *testing.T) {
	parsed, invalid := Parse(bodyFor(t, "go", []string{"cache.go"}, []string{"go.mod", "cache_test.go"}))
	if invalid != nil {
		t.Fatalf("language=go: %v, want 받음", invalid)
	}
	if parsed.Language != "go" {
		t.Fatalf("Submission.Language = %q", parsed.Language)
	}
	for _, wrong := range []string{"Go", "golang", "GO"} {
		if _, invalid := Parse(bodyFor(t, wrong, nil, nil)); invalid == nil || invalid.Reason != ReasonBadLanguage {
			t.Errorf("language=%q: %v, want bad_language", wrong, invalid)
		}
	}
}

// 깨지면 빨강: 규칙의 줄마다 하나씩 빼거나 넓히면 그 줄의 거절 · 받음 짝이 어긋난다(거절과 받음이 경계의 양쪽을 짝으로 둔다).
func TestRejectedPaths_Go는_테스트_파일과_작업_공간과_vendor와_문제의_것이_아닌_go_mod를_거절한다(t *testing.T) {
	cases := []struct {
		name        string
		files       []string
		tests       []string
		rejected    []string
		overwritten []string
	}{
		{
			name:  "거절과 이웃 이름",
			tests: []string{"go.mod", "cache_test.go", "a/go.mod", "a/helper_test.go"},
			files: []string{
				"cache.go",            // 괜찮다
				"x_test.go",           // _test.go — 테스트 생성기가 줍는다
				"a/b/x_test.go",       // 어느 깊이든
				"testdata/x_test.go",  // 어느 깊이든(폴더 이름과 상관없이)
				"cache_test.go",       // 테스트 파일과 같은 경로 — 거절이 먼저
				"go.work",             // 작업 공간
				"a/go.work.sum",       // 어느 깊이든
				"vendor/m/x.go",       // 폴더 조각 vendor
				"a/vendor/x.go",       // 어느 깊이의 폴더 조각이든
				"vendor/modules.txt",  // 〃(Go 가 아닌 파일도)
				"b/go.mod",            // 테스트에 같은 경로가 없는 go.mod — 하위 모듈
				"helper.go",           // 이웃: 괜찮다
				"testdata/x_test.txt", // 〃(.go 가 아니다)
				"x_test.go.txt",       // 〃(마지막이 _test.go 로 끝나지 않는다)
				"vendors/x.go",        // 〃(폴더 조각이 vendor 가 아니다)
				"a/vendor.go",         // 〃
				"go.sum",              // 〃(의존성이 없어 읽히지 않는다 — 설계 3.1 (1) "거절하지 않는 것")
				"go.mod.txt",          // 〃
				"x.s",                 // 〃(어셈블리 — 테스트 단계에서 Go 코드와 같은 등급)
				"x.c",                 // 〃(CGO_ENABLED=0 — 빌드에서 빠진다)
				"x.swig",              // 〃
				"_helper.go",          // 〃
				"conftest.py",         // 다른 언어의 규칙은 Go 에 걸리지 않는다
				"package.json",        // 〃
				"a.test.js",           // 〃
				"META-INF/x",          // 〃
				"ExtraTest.java",      // 〃
			},
			rejected: []string{
				"a/b/x_test.go", "a/go.work.sum", "a/vendor/x.go", "b/go.mod", "cache_test.go", "go.work",
				"testdata/x_test.go", "vendor/m/x.go", "vendor/modules.txt", "x_test.go",
			},
		},
		{
			// 대소문자만 다른 경로 · 파일이면서 폴더인 경로는 한 요청에 둘 수 없어(path_conflict · case_conflict) 따로 본다.
			name:     "이웃: 대문자 _TEST.GO · vendor 라는 파일",
			tests:    []string{"go.mod", "cache_test.go"},
			files:    []string{"X_TEST.GO", "vendor"},
			rejected: []string{},
		},
		{
			name:        "테스트 쪽에 같은 경로가 있는 go.mod 는 받고 덮는다",
			tests:       []string{"go.mod", "cache_test.go", "a/go.mod", "a/helper_test.go"},
			files:       []string{"cache.go", "go.mod", "a/go.mod"},
			rejected:    []string{},
			overwritten: []string{"a/go.mod", "go.mod"},
		},
		{
			name:     "테스트에 루트 go.mod 가 없을 때의 go.mod 는 거절",
			tests:    []string{"cache_test.go"},
			files:    []string{"cache.go", "go.mod"},
			rejected: []string{"go.mod"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			parsed, invalid := Parse(bodyFor(t, "go", testCase.files, testCase.tests))
			if invalid != nil {
				t.Fatal(invalid)
			}
			if got := parsed.RejectedPaths(); !reflect.DeepEqual(got, testCase.rejected) {
				t.Fatalf("RejectedPaths = %v\nwant %v", got, testCase.rejected)
			}
			if testCase.overwritten == nil {
				return
			}
			if got := parsed.OverwrittenPaths(); !reflect.DeepEqual(got, testCase.overwritten) {
				t.Fatalf("OverwrittenPaths = %v, want %v", got, testCase.overwritten)
			}
		})
	}
}

// 특성 시험(I17 · 명세 §26 "언어마다 제 규칙만"): Go 의 규칙은 다른 다섯 언어의 요청에 걸리지 않는다.
// 지금도 초록이어야 한다. 깨지면 빨강: goRejectedPaths 를 언어와 상관없이 걸면.
func TestRejectedPaths_다른_언어에는_Go의_규칙이_걸리지_않는다(t *testing.T) {
	goOnly := []string{"go.work", "a/go.work.sum", "vendor/m/x.go", "a/go.mod", "go.mod"}
	for _, language := range []string{"python", "javascript", "typescript", "java", "kotlin"} {
		t.Run(language, func(t *testing.T) {
			files := goOnly
			if language == "python" {
				files = append(append([]string{}, goOnly...), "x_test.go", "a/b/x_test.go") // Node 는 *_test.* 를 제 규칙으로 거절한다 — Python 에서만 본다
			}
			parsed, invalid := Parse(bodyFor(t, language, files, []string{"tests_only.txt"}))
			if invalid != nil {
				t.Fatal(invalid)
			}
			if got := parsed.RejectedPaths(); len(got) != 0 {
				t.Fatalf("RejectedPaths = %v, want [] (%s 요청에 Go 의 규칙이 걸렸다)", got, language)
			}
		})
	}
}
