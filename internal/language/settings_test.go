package language

import "testing"

// 명세 §28 "언어 설정이 종료 코드를 본다인 언어(Node)에서는 … Python 은 이 칸이 꺼져 있다(지금 그대로)" ·
// §26 "이미지(설정 이름 RUNNER_IMAGE_<언어>) — JS/TS 는 이미지 하나(images/node) · Java · Kotlin 은 이미지 하나(images/jvm)".
// P7-2b(12-05): java · kotlin 을 더했다 — 둘 다 종료 코드를 본다(TESTING.md "Java · Kotlin" — 결과에 없는 실패를 잡는 그물) ·
// 이미지 설정 RUNNER_IMAGE_JVM. 그래서 "모르는 이름"의 목록에서 "java" 를 뺐다(계약이 바뀌었다).
// P7-5b(12-24): rust 를 더했다 — "모르는 이름"의 목록에서 "rust" 를 뺐다(계약이 바뀌었다 — "cobol" 이 남는다).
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
		{"java", true, "RUNNER_IMAGE_JVM"},
		{"kotlin", true, "RUNNER_IMAGE_JVM"},
		{"rust", true, "RUNNER_IMAGE_RUST"},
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
	for _, unknown := range []string{"", "Python", "node", "js", "Java", "Kotlin", "jvm", "kt", "cobol", "Rust", "rs"} {
		if _, ok := Lookup(unknown); ok {
			t.Errorf("Lookup(%q) 를 안다고 한다", unknown)
		}
	}
}
