package rustcontract

import (
	"reflect"
	"strings"
	"testing"

	"runner/internal/configuration"
)

// 설계 p7-5c-rust-design.md 2.3 · 2.6: 이미지의 설정은 RUNNER_IMAGE_RUST(기본 runner-rust:1) 하나다. 켜는 언어 · 공백의 검사는 다른 언어와 같은 규칙이다
// (README "설정"). 비운 값은 다른 언어처럼 기본이고, 공백만 든 값은 공백이 든 값이다.

func load(extra map[string]string) (configuration.Configuration, error) {
	values := map[string]string{"RUNNER_ADDR": "127.0.0.1:17100", "RUNNER_SECRET": "secret"}
	for name, value := range extra {
		values[name] = value
	}
	return configuration.Load(func(name string) string { return values[name] })
}

// 깨지면 빨강: 기본값을 바꾸거나 · RUNNER_IMAGE_RUST 를 읽지 않거나 · 이미지의 대응을 다른 언어와 섞으면.
func TestLoad_켠_언어마다_제_이미지를_쓰고_rust의_이미지는_RUNNER_IMAGE_RUST다(t *testing.T) {
	images := map[string]string{
		"RUNNER_IMAGE_PYTHON": "py:7", "RUNNER_IMAGE_NODE": "node:7", "RUNNER_IMAGE_JVM": "jvm:7", "RUNNER_IMAGE_GO": "go:7", "RUNNER_IMAGE_RUST": "rust:7",
	}
	with := func(languages string) map[string]string {
		values := map[string]string{"RUNNER_LANGUAGES": languages}
		for name, value := range images {
			values[name] = value
		}
		return values
	}
	cases := []struct {
		label  string
		values map[string]string
		want   map[string]string
	}{
		{"기본 이미지", map[string]string{"RUNNER_LANGUAGES": "python,rust"}, map[string]string{"python": "runner-python:1", "rust": "runner-rust:1"}},
		{"비우면 기본", map[string]string{"RUNNER_LANGUAGES": "rust", "RUNNER_IMAGE_RUST": ""}, map[string]string{"rust": "runner-rust:1"}},
		{"rust 하나 · 앞뒤 공백", with(" rust "), map[string]string{"rust": "rust:7"}},
		{"일곱 언어", with("python,javascript,typescript,java,kotlin,go,rust"), map[string]string{
			"python": "py:7", "javascript": "node:7", "typescript": "node:7", "java": "jvm:7", "kotlin": "jvm:7", "go": "go:7", "rust": "rust:7"}},
		{"설정 없이 뜨면 rust 를 켜지 않는다", nil, map[string]string{"python": "runner-python:1"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.label, func(t *testing.T) {
			loaded, err := load(testCase.values)
			if err != nil {
				t.Fatal(err)
			}
			if got := loaded.Images(); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("Images() = %v, want %v", got, testCase.want)
			}
		})
	}
}

// 깨지면 빨강: 켠 rust 의 이미지 값의 공백을 보지 않거나 · 켜지 않은 rust 의 값까지 보거나 · 겹침 · 대소문자를 받으면.
func TestLoad_켠_rust의_이미지_설정에_공백이_들면_뜨지_않는다(t *testing.T) {
	for _, languages := range []string{"rust", "python,rust"} {
		for _, image := range []string{" ", "\t", "runner-rust:1 # 새 판", " runner-rust:1", "runner-rust:1\n"} {
			if _, err := load(map[string]string{"RUNNER_LANGUAGES": languages, "RUNNER_IMAGE_RUST": image}); err == nil || !strings.Contains(err.Error(), "RUNNER_IMAGE_RUST") {
				t.Errorf("RUNNER_LANGUAGES=%q RUNNER_IMAGE_RUST=%q: err = %v, want RUNNER_IMAGE_RUST 를 담은 오류", languages, image, err)
			}
		}
	}
	if _, err := load(map[string]string{"RUNNER_LANGUAGES": "python,go", "RUNNER_IMAGE_RUST": "runner-rust:1 # 새 판"}); err != nil {
		t.Errorf("rust 를 켜지 않았는데 RUNNER_IMAGE_RUST 를 보았다: %v", err)
	}
	for _, languages := range []string{"rust,rust", "Rust", "rs", "rust,"} {
		if _, err := load(map[string]string{"RUNNER_LANGUAGES": languages}); err == nil || !strings.Contains(err.Error(), "RUNNER_LANGUAGES") {
			t.Errorf("RUNNER_LANGUAGES=%q: err = %v, want RUNNER_LANGUAGES 를 담은 오류", languages, err)
		}
	}
}
