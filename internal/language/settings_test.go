package language

import "testing"

// 명세 §28 "언어 설정이 종료 코드를 본다인 언어(Node)에서는 … Python 은 이 칸이 꺼져 있다(지금 그대로)" ·
// §26 "이미지(설정 이름 RUNNER_IMAGE_<언어>) — JS/TS 는 이미지 하나(images/node)".
// verdict 의 Conclude 표는 ExitCodeLowers 를 손으로 넣어 시험하므로, 언어 설정의 값 자체는 여기서 본다(리뷰 1차: python 의 값을 바꿔도
// 단위 테스트가 모두 통과했다).
func TestLookup_언어마다_종료_코드를_보는지와_이미지_설정의_이름(t *testing.T) {
	cases := []struct {
		name           string
		exitCodeLowers bool
		imageVariable  string
	}{
		{Python, false, "RUNNER_IMAGE_PYTHON"},
		{JavaScript, true, "RUNNER_IMAGE_NODE"},
		{TypeScript, true, "RUNNER_IMAGE_NODE"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			settings, ok := Lookup(testCase.name)
			if !ok {
				t.Fatalf("Lookup(%q) 가 모른다고 한다", testCase.name)
			}
			if settings.Name != testCase.name {
				t.Errorf("Name = %q, want %q", settings.Name, testCase.name)
			}
			if settings.ExitCodeLowers != testCase.exitCodeLowers {
				t.Errorf("ExitCodeLowers = %v, want %v", settings.ExitCodeLowers, testCase.exitCodeLowers)
			}
			if settings.ImageVariable != testCase.imageVariable {
				t.Errorf("ImageVariable = %q, want %q", settings.ImageVariable, testCase.imageVariable)
			}
		})
	}
	for _, unknown := range []string{"", "Python", "node", "js", "java"} {
		if _, ok := Lookup(unknown); ok {
			t.Errorf("Lookup(%q) 를 안다고 한다", unknown)
		}
	}
}
