// 구현 전에는 컴파일되지 않는다 — node_junit_test.go 머리의 설명과 같다.
package languagecontract

import (
	"sort"
	"strings"
	"testing"

	"runner/internal/configuration"
)

// 명세 §26 "켜는 언어의 목록(RUNNER_LANGUAGES — 기본 python)" · "이미지(설정 이름 RUNNER_IMAGE_<언어>)".
// 틀린 값의 오류는 internal/configuration/languages_test.go(지금 있는 Load 로)가 본다. 여기서는 새 칸의 값.
//
// 정한 것: Configuration 에 칸 둘을 더한다 — Languages []string(켠 언어 · 겹침 없음 · 차례는 보지 않는다)과
// ImageNode string(RUNNER_IMAGE_NODE — javascript · typescript 가 함께 쓰는 이미지 하나 · 기본 runner-node:1 — RUNNER_IMAGE_PYTHON 의 꼴).

func load(t *testing.T, values map[string]string) configuration.Configuration {
	t.Helper()
	all := map[string]string{"RUNNER_ADDR": "127.0.0.1:17100", "RUNNER_SECRET": "secret"}
	for name, value := range values {
		all[name] = value
	}
	loaded, err := configuration.Load(func(name string) string { return all[name] })
	if err != nil {
		t.Fatal(err)
	}
	return loaded
}

func sortedLanguages(loaded configuration.Configuration) string {
	languages := append([]string{}, loaded.Languages...)
	sort.Strings(languages)
	return strings.Join(languages, ",")
}

func TestLoad_RUNNER_LANGUAGES가_없으면_python만_켜고_이미지는_지금과_같다(t *testing.T) {
	loaded := load(t, nil)
	if got := sortedLanguages(loaded); got != "python" {
		t.Fatalf("Languages = %q, want python (설정 없이 뜨면 Python 만 — 지금과 같다)", got)
	}
	if loaded.ImagePython != "runner-python:1" {
		t.Fatalf("ImagePython = %q, want runner-python:1 (무변경)", loaded.ImagePython)
	}
	if loaded.ImageNode != "runner-node:1" {
		t.Fatalf("ImageNode = %q, want runner-node:1 (RUNNER_IMAGE_PYTHON 의 기본과 같은 꼴)", loaded.ImageNode)
	}
}

func TestLoad_RUNNER_LANGUAGES의_언어를_켜고_RUNNER_IMAGE_NODE를_읽는다(t *testing.T) {
	loaded := load(t, map[string]string{"RUNNER_LANGUAGES": "typescript,python,javascript", "RUNNER_IMAGE_NODE": "runner-node:7"})
	if got := sortedLanguages(loaded); got != "javascript,python,typescript" {
		t.Fatalf("Languages = %q", got)
	}
	if loaded.ImageNode != "runner-node:7" {
		t.Fatalf("ImageNode = %q, want runner-node:7", loaded.ImageNode)
	}
	spaced := load(t, map[string]string{"RUNNER_LANGUAGES": " python , javascript "})
	if got := sortedLanguages(spaced); got != "javascript,python" {
		t.Fatalf("Languages = %q, want javascript,python (조각의 앞뒤 공백은 뗀다 — §28)", got)
	}
	only := load(t, map[string]string{"RUNNER_LANGUAGES": "javascript"})
	if got := sortedLanguages(only); got != "javascript" {
		t.Fatalf("Languages = %q, want javascript (python 을 켜지 않을 수도 있다)", got)
	}
}
