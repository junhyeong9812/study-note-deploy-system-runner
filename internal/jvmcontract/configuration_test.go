// 구현 전에는 컴파일되지 않는다 — jvm_junit_test.go 머리의 설명과 같다.
package jvmcontract

import (
	"sort"
	"strings"
	"testing"

	"runner/internal/configuration"
)

// 명세 §26 "이미지(설정 이름 RUNNER_IMAGE_<언어>) — Java · Kotlin 은 이미지 하나(images/jvm)".
// 정한 것: Configuration 에 칸 하나를 더한다 — ImageJVM string(RUNNER_IMAGE_JVM — java · kotlin 이 함께 쓰는 이미지 · 기본 runner-jvm:1 —
// RUNNER_IMAGE_NODE 와 같은 꼴). 틀린 값의 오류는 internal/configuration 의 테스트(지금 있는 Load 로)가 본다.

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

func TestLoad_RUNNER_IMAGE_JVM의_기본은_runner_jvm_1이고_설정하지_않으면_python만(t *testing.T) {
	loaded := load(t, nil)
	if got := sortedLanguages(loaded); got != "python" {
		t.Fatalf("Languages = %q, want python (설정 없이 뜨면 Python 만 — 지금과 같다)", got)
	}
	if loaded.ImageJVM != "runner-jvm:1" {
		t.Fatalf("ImageJVM = %q, want runner-jvm:1 (RUNNER_IMAGE_NODE 의 기본 runner-node:1 과 같은 꼴)", loaded.ImageJVM)
	}
	if loaded.ImagePython != "runner-python:1" || loaded.ImageNode != "runner-node:1" {
		t.Fatalf("다른 이미지의 기본이 바뀌었다: python=%q node=%q", loaded.ImagePython, loaded.ImageNode)
	}
}

func TestLoad_java와_kotlin을_켜고_RUNNER_IMAGE_JVM을_읽는다(t *testing.T) {
	loaded := load(t, map[string]string{"RUNNER_LANGUAGES": "kotlin,python,java,javascript,typescript", "RUNNER_IMAGE_JVM": "runner-jvm:7"})
	if got := sortedLanguages(loaded); got != "java,javascript,kotlin,python,typescript" {
		t.Fatalf("Languages = %q", got)
	}
	if loaded.ImageJVM != "runner-jvm:7" {
		t.Fatalf("ImageJVM = %q, want runner-jvm:7", loaded.ImageJVM)
	}
	only := load(t, map[string]string{"RUNNER_LANGUAGES": " kotlin "})
	if got := sortedLanguages(only); got != "kotlin" {
		t.Fatalf("Languages = %q, want kotlin (java 없이 kotlin 만 켤 수도 있다 · 앞뒤 공백은 뗀다)", got)
	}
}
