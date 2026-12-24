package verdict

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// 설계 p7-5c-rust-design.md 2.3 의 P1 ~ P9 — 러너가 읽는 규칙마다 하나씩.

const passedOutput = "\nrunning 1 test\ntest works ... ok\n\ntest result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 3 filtered out; finished in 0.00s\n\n"

func rustLine(target, name string, exitCode int, output string) string {
	return fmt.Sprintf(`{"kind":"test","target":%q,"name":%q,"exit_code":%d,"milliseconds":1500,"output":%q}`+"\n",
		target, name, exitCode, base64.StdEncoding.EncodeToString([]byte(output)))
}

func rustFile(target, lines string) string {
	return fmt.Sprintf(`{"kind":"start","target":%q}`+"\n%s"+`{"kind":"end","target":%q}`+"\n", target, lines, target)
}

// 깨지면 빨강: P4 에서 완료 줄을 보지 않으면(종료 0 이면 통과) "exit(0)" · "줄의 가운데" · "0 tests" · P3 ~ P7 의 갈래 하나를 바꾸면 그 줄.
func TestParseRustTests_종료_코드와_완료_줄마다의_결과(t *testing.T) {
	cases := []struct {
		label    string
		exitCode int
		output   string
		outcome  string
		message  string // 메시지에 든 글(통과는 빈 메시지)
	}{
		{"종료 0 · 완료 줄", 0, passedOutput, OutcomePassed, ""},
		{"종료 0 · 앞에 직접 찍은 글", 0, "직접 찍은 글" + passedOutput, OutcomePassed, ""},
		{"종료 0 · 완료 줄이 출력의 맨 앞", 0, "test result: ok. 1 passed; 0 failed; 0 ignored; 0 measured\n", OutcomePassed, ""},
		{"종료 0 · 건너뜀의 줄이 출력의 맨 앞", 0, "test result: ok. 0 passed; 0 failed; 1 ignored; 0 measured\n", OutcomeSkipped, "1 ignored"},
		{"종료 0 · 건너뜀", 0, "test works ... ignored\n\ntest result: ok. 0 passed; 0 failed; 1 ignored; 0 measured\n", OutcomeSkipped, "ignored"},
		{"종료 0 · 완료 줄 없음 — exit(0)", 0, "\nrunning 1 test\ntest works ... ", OutcomeError, "끝나기 전에"},
		{"종료 0 · 줄의 가운데에 든 완료 글", 0, "x test result: ok. 1 passed; 0 failed; 0 ignored;\n", OutcomeError, "끝나기 전에"},
		{"종료 0 · 돌린 테스트 0개", 0, "test result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 4 filtered out\n", OutcomeError, "끝나기 전에"},
		{"종료 101 — 완료 줄을 찍었어도 실패", 101, passedOutput + "---- works stdout ----\npanicked at src/lib.rs:4:43\n", OutcomeFailed, "panicked at src/lib.rs:4:43"},
		{"종료 134", 134, "has overflowed its stack\n", OutcomeError, "134"},
		{"종료 139 — 완료 줄이 있어도 통과가 아니다", 139, passedOutput, OutcomeError, "139"},
	}
	for _, testCase := range cases {
		t.Run(testCase.label, func(t *testing.T) {
			results, err := ParseRustTests([]byte(rustFile("cache", rustLine("cache", "works", testCase.exitCode, testCase.output))))
			if err != nil || len(results) != 1 {
				t.Fatalf("results = %v, err = %v, want 하나", results, err)
			}
			result := results[0]
			if result.Name != "cache::works" || result.DurationSeconds != 1.5 {
				t.Errorf("이름 · 시간 = %q · %v, want cache::works · 1.5", result.Name, result.DurationSeconds)
			}
			if result.Outcome != testCase.outcome || !strings.Contains(result.Message, testCase.message) || (testCase.message == "" && result.Message != "") {
				t.Errorf("결과 = %q · %q, want %q · %q 이 든 메시지", result.Outcome, result.Message, testCase.outcome, testCase.message)
			}
		})
	}
}

// 깨지면 빨강: 메시지를 출력 전체로 실으면(머리 앞의 글이 섞인다) · 머리를 이름과 견주지 않으면.
func TestParseRustTests_실패의_메시지는_붙잡힌_출력부터다(t *testing.T) {
	header := "---- 순서::최근 stdout ----\n"
	for label, before := range map[string]string{"앞에 다른 글": "running 1 test\ntest 순서::최근 ... FAILED\n\nfailures:\n\n", "머리가 출력의 맨 앞(끝만 남은 긴 출력)": ""} {
		results, err := ParseRustTests([]byte(rustFile("cache", rustLine("cache", "순서::최근", 101, before+header+"1 이 버려졌다\n"))))
		if err != nil || results[0].Name != "cache::순서::최근" || results[0].Message != "1 이 버려졌다\n" {
			t.Errorf("%s: results = %+v, err = %v", label, results, err)
		}
	}
}

// 비정상 종료의 까닭은 출력의 끝에 있다. 스크립트가 남기는 4KiB 에 러너의 한 줄을 붙여도 상한 안이고, 끝은 남고 앞이 잘린다(글자를 가르지 않는다).
// 깨지면 빨강: 러너의 줄을 붙인 뒤 뒤쪽을 자르면 · 붙인 길이를 빼지 않으면(상한을 넘는다) · 글자의 가운데를 자르면.
func TestParseRustTests_긴_출력은_앞을_자르고_까닭이_적힌_끝을_남긴다(t *testing.T) {
	const cause = "\nthread 'works' has overflowed its stack\n"
	for padding := 0; padding < 3; padding++ { // 자르는 자리가 세 바이트 글자의 어디에 놓이든
		output := strings.Repeat("x", padding) + strings.Repeat("가", (MaxMessageBytes-padding-len(cause))/3) + cause
		results, err := ParseRustTests([]byte(rustFile("cache", rustLine("cache", "works", 134, output))))
		if err != nil {
			t.Fatal(err)
		}
		message := results[0].Message
		if !strings.HasPrefix(message, "runner: ") || !strings.Contains(message, "134") || !strings.HasSuffix(message, cause) {
			t.Errorf("앞이나 끝이 잘렸다: %.120q … %q", message, message[len(message)-60:])
		}
		if len(message) > MaxMessageBytes || len(message) < MaxMessageBytes-2 || !utf8.ValidString(message) || strings.ContainsRune(message, utf8.RuneError) {
			t.Errorf("길이 %d · 온전한 글자 %v, want %d 이하(글자 하나 안쪽) · 온전한 UTF-8", len(message), utf8.ValidString(message), MaxMessageBytes)
		}
	}
}

// 깨지면 빨강: P1 · P8 의 줄 하나를 빼면 그 사례가 오류 없이 읽힌다(exit_code 의 칸이 없는 줄을 0 으로 읽는 것 포함).
func TestParseRustTests_읽지_못한_결과는_전체를_버린다(t *testing.T) {
	works := rustLine("cache", "works", 0, passedOutput)
	for label, document := range map[string]string{
		"빈 파일":                    "",
		"JSON 이 아닌 줄":             rustFile("cache", works+"끼어든 글\n"),
		"잘린 줄":                    rustFile("cache", works)[:60],
		"모르는 kind":                rustFile("cache", works+`{"kind":"pass","target":"cache","name":"x"}`+"\n"),
		"빈 target 의 start · end":  rustFile("", "") + rustFile("cache", works),
		"빈 target":                rustFile("cache", works+strings.Replace(works, `"target":"cache"`, `"target":""`, 1)),
		"빈 name":                  rustFile("cache", rustLine("cache", "", 0, passedOutput)),
		"exit_code 가 없음":          rustFile("cache", strings.Replace(works, `"exit_code":0,`, "", 1)),
		"output 이 base64 가 아님":    rustFile("cache", `{"kind":"test","target":"cache","name":"works","exit_code":0,"output":"%%"}`+"\n"),
		"end 가 없는 바이너리":           rustFile("cache", works) + `{"kind":"start","target":"speed"}` + "\n",
		"start 가 없는 바이너리의 test 줄": rustFile("speed", works),
	} {
		t.Run(label, func(t *testing.T) {
			if results, err := ParseRustTests([]byte(document)); !errors.Is(err, ErrUnreadable) {
				t.Fatalf("results = %v, err = %v, want ErrUnreadable", results, err)
			}
		})
	}
}

// P9 · 테스트가 0개인 파일은 오류가 아니다. 깨지면 빨강: 같은 이름을 하나로 합치면 · 테스트 없는 바이너리를 오류로 만들면.
func TestParseRustTests_같은_이름은_두_줄_그대로이고_0개인_바이너리는_오류가_아니다(t *testing.T) {
	works := rustLine("cache", "works", 0, passedOutput)
	results, err := ParseRustTests([]byte(rustFile("empty", "") + rustFile("cache", works+works)))
	if err != nil || len(results) != 2 {
		t.Fatalf("results = %v, err = %v, want 두 줄", results, err)
	}
	if status, reason := Judge(results, nil); status != StatusIncomplete || reason != ReasonDuplicateTests {
		t.Fatalf("Judge = %q · %q, want incomplete · duplicate_tests", status, reason)
	}
	if results, err := ParseRustTests([]byte(rustFile("empty", ""))); err != nil || len(results) != 0 {
		t.Fatalf("results = %v, err = %v, want 0개 · 오류 없음(Judge 가 no_tests)", results, err)
	}
}
