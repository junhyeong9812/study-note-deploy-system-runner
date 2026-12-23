package configuration

import (
	"strings"
	"testing"
)

// 명세 §26 "켜는 언어의 목록" · §27 "설정의 검사와 관측": 뜰 때 RUNNER_LANGUAGES 의 빈 값 · 겹침 · 모르는 이름과 그 언어의 이미지 설정을 본다
// (틀리면 까닭 한 줄을 남기고 뜨지 않는다 — Load 가 오류를 돌려주면 러너는 뜨지 않는다).
// 이 파일은 지금 있는 Load 만 쓴다(구현 전에도 컴파일된다). 새 칸(Languages · ImageNode)은 internal/languagecontract 가 본다.
//
// 정한 것(TESTING.md "언어를 더하는 틀"):
//   - RUNNER_LANGUAGES 는 쉼표 목록. 설정하지 않거나 빈 글이면 python 하나(지금과 같다 — 다른 설정의 "비면 기본"과 같은 꼴).
//   - 이름은 python · javascript · typescript(요청의 language 와 같은 낱말 · 대소문자 그대로). 조각의 앞뒤 공백은 뗀다(§28).
//     뗀 뒤의 빈 조각 · 겹침 · 모르는 이름은 틀림.
//   - 이미지의 설정은 언어의 이미지마다 하나: RUNNER_IMAGE_PYTHON(기본 runner-python:1) · RUNNER_IMAGE_NODE(javascript · typescript 가 함께 쓴다 ·
//     기본 runner-node:1). 켠 언어의 이미지 설정에 공백(빈칸 · 탭 · 줄바꿈)이 들면 틀림(Docker 의 이미지 이름이 될 수 없다 —
//     .env 의 줄 끝 주석이 값에 섞이는 실수). 켜지 않은 언어의 이미지 설정은 보지 않는다.
//   - 오류의 글에 틀린 설정의 이름(RUNNER_LANGUAGES · RUNNER_IMAGE_NODE …)이 든다.

func lookupOf(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func required(extra map[string]string) map[string]string {
	values := map[string]string{"RUNNER_ADDR": "127.0.0.1:17100", "RUNNER_SECRET": "secret"}
	for name, value := range extra {
		values[name] = value
	}
	return values
}

func TestLoad_RUNNER_LANGUAGES가_틀리면_그_이름을_담은_오류(t *testing.T) {
	for _, languages := range []string{
		"python,python",                    // 겹침
		"javascript,typescript,javascript", // 겹침
		"python,cobol",                     // 모르는 이름
		"cobol",                            // 모르는 이름 하나만(P7-2b 에서 java · P7-5a 에서 go 가 아는 이름이 되어 바꿨다)
		"Java",                             // 대소문자(java 는 소문자만)
		"java,kotlin,java",                 // 겹침(JVM)
		"Python",                           // 대소문자
		"python,",                          // 빈 조각
		",python",                          // 빈 조각
		"python,,javascript",               // 빈 조각
		",",                                // 빈 조각만
		"python, ,javascript",              // 공백만 든 조각(떼면 빈 조각)
		"python, python",                   // 떼면 겹침
	} {
		t.Run(languages, func(t *testing.T) {
			_, err := Load(lookupOf(required(map[string]string{"RUNNER_LANGUAGES": languages, "RUNNER_IMAGE_NODE": "runner-node:1"})))
			if err == nil {
				t.Fatalf("RUNNER_LANGUAGES=%q 를 받았다 — 뜨지 않아야 한다", languages)
			}
			if !strings.Contains(err.Error(), "RUNNER_LANGUAGES") {
				t.Fatalf("오류의 글에 RUNNER_LANGUAGES 가 없다: %v", err)
			}
		})
	}
}

func TestLoad_RUNNER_LANGUAGES의_맞는_값은_받는다(t *testing.T) {
	for _, languages := range []string{"", "python", "javascript", "typescript", "python,javascript,typescript", "typescript,python", " python , javascript ", "python,\ttypescript",
		"java", "kotlin", "python,java,kotlin", "kotlin, java", "python,javascript,typescript,java,kotlin"} {
		t.Run(languages, func(t *testing.T) {
			if _, err := Load(lookupOf(required(map[string]string{"RUNNER_LANGUAGES": languages}))); err != nil {
				t.Fatalf("RUNNER_LANGUAGES=%q: %v, want 받음", languages, err)
			}
		})
	}
}

func TestLoad_켠_언어의_이미지_설정에_공백이_들면_그_이름을_담은_오류(t *testing.T) {
	cases := []struct {
		name      string
		values    map[string]string
		variable  string
		wantError bool
	}{
		{"Node 를 켜고 RUNNER_IMAGE_NODE 에 줄 끝 주석", map[string]string{"RUNNER_LANGUAGES": "python,javascript", "RUNNER_IMAGE_NODE": "runner-node:1 # 새 판"}, "RUNNER_IMAGE_NODE", true},
		{"typescript 만 켜도 RUNNER_IMAGE_NODE 를 본다", map[string]string{"RUNNER_LANGUAGES": "typescript", "RUNNER_IMAGE_NODE": "runner-node:1\t"}, "RUNNER_IMAGE_NODE", true},
		{"Python 을 켜고 RUNNER_IMAGE_PYTHON 에 빈칸", map[string]string{"RUNNER_IMAGE_PYTHON": "runner-python:1 x"}, "RUNNER_IMAGE_PYTHON", true},
		{"Node 를 켜지 않으면 RUNNER_IMAGE_NODE 를 보지 않는다", map[string]string{"RUNNER_LANGUAGES": "python", "RUNNER_IMAGE_NODE": "runner-node:1 # 새 판"}, "", false},
		{"Python 을 켜지 않으면 RUNNER_IMAGE_PYTHON 을 보지 않는다", map[string]string{"RUNNER_LANGUAGES": "javascript", "RUNNER_IMAGE_PYTHON": "x y"}, "", false},
		{"Node 를 켜고 RUNNER_IMAGE_NODE 를 비우면 기본", map[string]string{"RUNNER_LANGUAGES": "javascript,typescript"}, "", false},
		// P7-2b — RUNNER_IMAGE_JVM 도 같은 규칙(java · kotlin 이 함께 쓴다)
		{"Java 를 켜고 RUNNER_IMAGE_JVM 에 줄 끝 주석", map[string]string{"RUNNER_LANGUAGES": "python,java", "RUNNER_IMAGE_JVM": "runner-jvm:1 # 새 판"}, "RUNNER_IMAGE_JVM", true},
		{"kotlin 만 켜도 RUNNER_IMAGE_JVM 을 본다", map[string]string{"RUNNER_LANGUAGES": "kotlin", "RUNNER_IMAGE_JVM": "runner-jvm:1\n"}, "RUNNER_IMAGE_JVM", true},
		{"JVM 을 켜지 않으면 RUNNER_IMAGE_JVM 을 보지 않는다", map[string]string{"RUNNER_LANGUAGES": "python,javascript", "RUNNER_IMAGE_JVM": "runner-jvm:1 # 새 판"}, "", false},
		{"JVM 을 켜고 RUNNER_IMAGE_JVM 을 비우면 기본", map[string]string{"RUNNER_LANGUAGES": "java,kotlin"}, "", false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := Load(lookupOf(required(testCase.values)))
			if !testCase.wantError {
				if err != nil {
					t.Fatalf("%v, want 받음", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("받았다 — 뜨지 않아야 한다")
			}
			if !strings.Contains(err.Error(), testCase.variable) {
				t.Fatalf("오류의 글에 %s 가 없다: %v", testCase.variable, err)
			}
		})
	}
}
