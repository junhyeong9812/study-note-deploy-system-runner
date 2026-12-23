// 구현 전에는 컴파일되지 않는다 — go_test_json_test.go 머리의 설명과 같다.
package gocontract

import (
	"reflect"
	"strings"
	"testing"

	"runner/internal/configuration"
)

// 설계 3.1 (3) · I18: Configuration 에 칸 하나 — ImageGo string(RUNNER_IMAGE_GO · 기본 runner-go:1). 켜는 언어 · 공백의 검사는 지금의 규칙이 그대로 덮는다.

func valuesWith(extra map[string]string) map[string]string {
	values := map[string]string{"RUNNER_ADDR": "127.0.0.1:17100", "RUNNER_SECRET": "secret"}
	for name, value := range extra {
		values[name] = value
	}
	return values
}

func load(t *testing.T, extra map[string]string) configuration.Configuration {
	t.Helper()
	values := valuesWith(extra)
	loaded, err := configuration.Load(func(name string) string { return values[name] })
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

// 깨지면 빨강: 기본값을 바꾸거나 · Images() 에 go 를 싣지 않거나 · RUNNER_IMAGE_GO 를 읽지 않으면.
func TestLoad_go를_켜고_RUNNER_IMAGE_GO를_읽는다(t *testing.T) {
	defaulted := load(t, map[string]string{"RUNNER_LANGUAGES": "python,go"})
	if defaulted.ImageGo != "runner-go:1" {
		t.Fatalf("ImageGo = %q, want runner-go:1", defaulted.ImageGo)
	}
	if want := map[string]string{"python": "runner-python:1", "go": "runner-go:1"}; !reflect.DeepEqual(defaulted.Images(), want) {
		t.Fatalf("Images() = %v, want %v", defaulted.Images(), want)
	}
	only := load(t, map[string]string{"RUNNER_LANGUAGES": " go ", "RUNNER_IMAGE_GO": "runner-go:7"})
	if want := map[string]string{"go": "runner-go:7"}; !reflect.DeepEqual(only.Images(), want) {
		t.Fatalf("Images() = %v, want %v (go 하나만 켤 수 있다 · 앞뒤 공백은 뗀다)", only.Images(), want)
	}
	// 설정 없이 뜨면 지금처럼 python 하나다(go 를 켜지 않는다).
	if got := load(t, nil).Languages; !reflect.DeepEqual(got, []string{"python"}) {
		t.Fatalf("설정 없이 Languages = %v, want [python]", got)
	}
}

// 깨지면 빨강: 켠 go 의 이미지 값의 공백을 보지 않으면 · 켜지 않은 go 의 값까지 보면(대조).
func TestLoad_켠_go의_이미지_설정에_공백이_들면_뜨지_않는다(t *testing.T) {
	for _, languages := range []string{"python,go", "go"} {
		values := valuesWith(map[string]string{"RUNNER_LANGUAGES": languages, "RUNNER_IMAGE_GO": "runner-go:1 # 새 판"})
		_, err := configuration.Load(func(name string) string { return values[name] })
		if err == nil || !strings.Contains(err.Error(), "RUNNER_IMAGE_GO") {
			t.Fatalf("RUNNER_LANGUAGES=%q: err = %v, want RUNNER_IMAGE_GO 를 담은 오류", languages, err)
		}
	}
	load(t, map[string]string{"RUNNER_LANGUAGES": "python,java", "RUNNER_IMAGE_GO": "runner-go:1 # 새 판"}) // 켜지 않았으면 보지 않는다
	for _, wrong := range []string{"go,go", "Go", "golang"} {
		values := valuesWith(map[string]string{"RUNNER_LANGUAGES": wrong})
		if _, err := configuration.Load(func(name string) string { return values[name] }); err == nil {
			t.Errorf("RUNNER_LANGUAGES=%q 를 받았다 — 겹침 · 대소문자 · 다른 이름은 뜨지 않아야 한다", wrong)
		}
	}
}
