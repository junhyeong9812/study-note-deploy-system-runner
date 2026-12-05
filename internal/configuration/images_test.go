package configuration

import (
	"reflect"
	"testing"
)

// 명세 §26 · §28 "RUNNER_IMAGE_NODE 를 javascript · typescript 가 함께 쓴다" · RUNNER_IMAGE_PYTHON 은 python 의 것.
// Images 는 켠 언어 → 그 언어를 돌리는 이미지(켜지 않은 언어는 없다). 리뷰 1차: 이미지의 대응을 바꿔도 단위 테스트가 살아남았다.
func TestImages_켠_언어마다_그_언어의_이미지_설정의_값(t *testing.T) {
	cases := []struct {
		name   string
		values map[string]string
		want   map[string]string
	}{
		{"설정 없이 — python 하나 · 기본 이미지", nil, map[string]string{"python": "runner-python:1"}},
		{"세 언어 · 기본 이미지", map[string]string{"RUNNER_LANGUAGES": "python,javascript,typescript"},
			map[string]string{"python": "runner-python:1", "javascript": "runner-node:1", "typescript": "runner-node:1"}},
		{"세 언어 · 설정한 이미지(서로 다른 값)", map[string]string{"RUNNER_LANGUAGES": "typescript,python,javascript", "RUNNER_IMAGE_PYTHON": "py-image:7", "RUNNER_IMAGE_NODE": "node-image:9"},
			map[string]string{"python": "py-image:7", "javascript": "node-image:9", "typescript": "node-image:9"}},
		{"Node 만 — python 이 없다", map[string]string{"RUNNER_LANGUAGES": "javascript", "RUNNER_IMAGE_PYTHON": "py-image:7", "RUNNER_IMAGE_NODE": "node-image:9"},
			map[string]string{"javascript": "node-image:9"}},
		{"typescript 만", map[string]string{"RUNNER_LANGUAGES": "typescript", "RUNNER_IMAGE_NODE": "node-image:9"},
			map[string]string{"typescript": "node-image:9"}},
		// P7-2b — RUNNER_IMAGE_JVM 을 java · kotlin 이 함께 쓴다(기본 runner-jvm:1)
		{"다섯 언어 · 기본 이미지", map[string]string{"RUNNER_LANGUAGES": "python,javascript,typescript,java,kotlin"},
			map[string]string{"python": "runner-python:1", "javascript": "runner-node:1", "typescript": "runner-node:1", "java": "runner-jvm:1", "kotlin": "runner-jvm:1"}},
		{"JVM · 설정한 이미지(다른 값과 섞이지 않는다)", map[string]string{"RUNNER_LANGUAGES": "kotlin,java,javascript", "RUNNER_IMAGE_NODE": "node-image:9", "RUNNER_IMAGE_JVM": "jvm-image:3"},
			map[string]string{"java": "jvm-image:3", "kotlin": "jvm-image:3", "javascript": "node-image:9"}},
		{"kotlin 만", map[string]string{"RUNNER_LANGUAGES": "kotlin", "RUNNER_IMAGE_JVM": "jvm-image:3"},
			map[string]string{"kotlin": "jvm-image:3"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			loaded, err := Load(lookupOf(required(testCase.values)))
			if err != nil {
				t.Fatal(err)
			}
			if got := loaded.Images(); !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("Images = %v, want %v", got, testCase.want)
			}
		})
	}
}
