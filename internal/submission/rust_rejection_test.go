package submission

import (
	"reflect"
	"testing"
)

// 설계 p7-5c-rust-design.md 2.4. 검사기(study-note scripts/notes/check_notes.py 의 rejected_by_rust_runner)가 같은 경로 목록으로 같은 답을 내야 한다 —
// 이 목록을 고치면 그쪽도 고친다.
// 깨지면 빨강: 규칙의 줄마다 하나씩 빼거나 넓히면(예: build.rs 를 어느 깊이든으로) 그 줄의 거절 · 받음 짝이 어긋난다.
func TestRejectedPaths_Rust는_테스트_폴더와_빌드_스크립트와_문제의_것이_아닌_빌드_설정을_거절한다(t *testing.T) {
	cases := []struct {
		name        string
		files       []string
		tests       []string
		rejected    []string
		overwritten []string
	}{
		{
			name:  "거절과 이웃 이름",
			tests: []string{"Cargo.toml", "Cargo.lock", "tests/cache.rs"},
			files: []string{
				"src/lib.rs",
				"tests/cache.rs",        // 테스트 파일과 같은 경로 — 거절이 먼저
				"tests/extra.rs",        // cargo 가 줍는다
				"tests/common/mod.rs",   // 첫 조각이 tests 면 어느 깊이든
				"build.rs",              // 루트의 빌드 스크립트
				"src/build.rs",          // 이웃: 평범한 모듈
				"src/tests/helper.rs",   // 〃(첫 조각이 tests 가 아니다)
				"src/tests.rs",          // 〃
				"inner/Cargo.toml",      // 테스트에 같은 경로가 없는 설정
				"inner/Cargo.lock",      // 〃
				"src/Cargo.toml.txt",    // 이웃
				"rust-toolchain.toml",   // 도구의 판
				"src/rust-toolchain",    // 어느 깊이든
				"src/rust-toolchain.rs", // 이웃
				"src/main.rs",           // 받는다 — 테스트 단계에서 실행되지 않는다
				"src/bin/tool.rs",       // 〃
				"examples/show.rs",      // 〃
				"benches/speed.rs",      // 〃
				"go.work", "x_test.go",  // 다른 언어의 규칙은 Rust 에 걸리지 않는다
				"conftest.py", "a.test.js", // 〃
			},
			rejected: []string{
				"build.rs", "inner/Cargo.lock", "inner/Cargo.toml", "rust-toolchain.toml", "src/rust-toolchain",
				"tests/cache.rs", "tests/common/mod.rs", "tests/extra.rs",
			},
		},
		{
			name:        "테스트 쪽에 같은 경로가 있는 Cargo.toml · Cargo.lock 은 받고 덮는다",
			tests:       []string{"Cargo.toml", "Cargo.lock", "tests/cache.rs"},
			files:       []string{"src/lib.rs", "Cargo.toml", "Cargo.lock"},
			rejected:    []string{},
			overwritten: []string{"Cargo.lock", "Cargo.toml"},
		},
		{
			name:     "테스트에 루트 Cargo.toml 이 없을 때는 거절",
			tests:    []string{"tests/cache.rs"},
			files:    []string{"src/lib.rs", "Cargo.toml", "Cargo.lock"},
			rejected: []string{"Cargo.lock", "Cargo.toml"},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			parsed, invalid := Parse(bodyFor(t, "rust", testCase.files, testCase.tests))
			if invalid != nil {
				t.Fatal(invalid)
			}
			if got := parsed.RejectedPaths(); !reflect.DeepEqual(got, testCase.rejected) {
				t.Fatalf("RejectedPaths = %v\nwant %v", got, testCase.rejected)
			}
			if testCase.overwritten != nil && !reflect.DeepEqual(parsed.OverwrittenPaths(), testCase.overwritten) {
				t.Fatalf("OverwrittenPaths = %v, want %v", parsed.OverwrittenPaths(), testCase.overwritten)
			}
		})
	}
}

// 깨지면 빨강: rustRejectedPaths 를 언어와 상관없이 걸면.
func TestRejectedPaths_다른_언어에는_Rust의_규칙이_걸리지_않는다(t *testing.T) {
	rustOnly := []string{"tests/extra.rs", "build.rs", "Cargo.toml", "a/Cargo.lock", "rust-toolchain"}
	for _, language := range []string{"python", "javascript", "typescript", "java", "kotlin", "go"} {
		parsed, invalid := Parse(bodyFor(t, language, rustOnly, []string{"tests_only.txt"}))
		if invalid != nil {
			t.Fatal(invalid)
		}
		if got := parsed.RejectedPaths(); len(got) != 0 {
			t.Errorf("%s: RejectedPaths = %v, want []", language, got)
		}
	}
}
