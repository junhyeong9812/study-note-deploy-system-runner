package submission

import (
	"reflect"
	"testing"
)

// 설계 p7-5c-rust-design.md 2.4 의 표 — 이름마다 하나씩 따로 넣는다(함께 넣으면 한 규칙이 다른 규칙의 빈자리를 가린다). 대소문자는 그대로 본다.
// 깨지면 빨강: 규칙의 이름 하나를 빼면 · 깊이를 넓히거나 좁히면 · 대소문자를 무시하면 · 앞이나 뒤가 같은 이름까지 잡으면.
func TestRejectedPaths_Rust의_이름마다의_거절과_바로_옆의_이름(t *testing.T) {
	problem := []string{"Cargo.toml"} // Cargo.lock 이 없는 문제
	for path, want := range map[string]bool{
		"tests/extra.rs":          true,
		"tests/data/table.txt":    true,
		"tests/Cargo.toml":        true,
		"Tests/extra.rs":          false,
		"test/extra.rs":           false,
		"tests_support/extra.rs":  false,
		"src/tests/mod.rs":        false,
		"build.rs":                true,
		"Build.rs":                false,
		"build.rs.txt":            false,
		"prebuild.rs":             false,
		"src/build.rs":            false,
		"inner/build.rs":          false,
		"Cargo.toml":              false, // 문제의 것으로 덮인다
		"Cargo.lock":              true,  // 문제에 같은 경로가 없다
		"src/Cargo.toml":          true,
		"a/b/Cargo.lock":          true,
		"inner/cargo.toml":        false,
		"Cargo.toml.orig":         false,
		"MyCargo.toml":            false,
		"rust-toolchain":          true,
		"rust-toolchain.toml":     true,
		"a/b/rust-toolchain":      true,
		"a/b/rust-toolchain.toml": true,
		"Rust-toolchain":          false,
		"rust-toolchain.toml.txt": false,
		"rust-toolchain/note.rs":  false,
		"src/main.rs":             false,
		"src/bin/build.rs":        false,
		"examples/show.rs":        false,
		"benches/speed.rs":        false,
		"cargo/config.toml":       false,
	} {
		t.Run(path, func(t *testing.T) {
			parsed, invalid := Parse(bodyFor(t, "rust", []string{"src/lib.rs", path}, problem))
			if invalid != nil {
				t.Fatal(invalid)
			}
			wanted := []string{}
			if want {
				wanted = []string{path}
			}
			if got := parsed.RejectedPaths(); !reflect.DeepEqual(got, wanted) {
				t.Fatalf("RejectedPaths = %v, want %v", got, wanted)
			}
		})
	}
}

// README "앞의 셋은 테스트 파일과 같은 경로여도 거절이 먼저" · 깊은 자리의 Cargo.toml 도 문제의 것이면 덮는다.
// 깨지면 빨강: 덮어쓰기를 거절보다 먼저 보면 · 덮어쓰기를 루트에서만 허락하면.
func TestRejectedPaths_Rust의_문제와_같은_경로(t *testing.T) {
	same := []string{"build.rs", "inner/Cargo.toml", "rust-toolchain", "rust-toolchain.toml", "tests/cache.rs"}
	parsed, invalid := Parse(bodyFor(t, "rust", append([]string{"src/lib.rs"}, same...), append([]string{"Cargo.toml"}, same...)))
	if invalid != nil {
		t.Fatal(invalid)
	}
	if got, want := parsed.RejectedPaths(), []string{"build.rs", "rust-toolchain", "rust-toolchain.toml", "tests/cache.rs"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("RejectedPaths = %v, want %v", got, want)
	}
}

// 설계 2.4 ".cargo/config.toml 은 러너가 모든 언어에서 거절한다". 깨지면 빨강: 점으로 시작하는 조각을 받으면.
func TestParse_Rust의_점으로_시작하는_설정_폴더는_받지_않는다(t *testing.T) {
	for _, path := range []string{".cargo/config.toml", ".cargo/config", "src/.cargo/config.toml"} {
		if _, invalid := Parse(bodyFor(t, "rust", []string{"src/lib.rs", path}, []string{"Cargo.toml"})); invalid == nil {
			t.Errorf("%s 를 받았다", path)
		}
	}
}
