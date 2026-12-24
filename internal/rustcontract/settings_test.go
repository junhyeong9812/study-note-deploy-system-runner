// Package rustcontract 는 러너의 Rust 를 구현을 보지 않고 설계(p7-5c-rust-design.md 2.3)에서 쓴 단위 테스트다.
package rustcontract

import (
	"encoding/base64"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"runner/internal/language"
	"runner/internal/verdict"
)

func rustSettings(t *testing.T) language.Settings {
	t.Helper()
	settings, ok := language.Lookup("rust")
	if !ok {
		t.Fatal(`language.Lookup("rust") 가 모른다고 한다`)
	}
	return settings
}

// 설계 2.3 의 표. 깨지면 빨강: 칸 하나의 값을 바꾸면.
func TestLookup_Rust_언어_설정의_값(t *testing.T) {
	settings := rustSettings(t)
	got := []any{settings.Name, settings.ImageVariable, settings.Command, settings.ResultPath, settings.BuildFailedMarker, settings.ExitCodeLowers, settings.RunsWorkspaceExecutables}
	want := []any{"rust", "RUNNER_IMAGE_RUST", []string{"runner-rust-test"}, "/work/tmp/result.jsonl", "/work/tmp/build-failed", true, true}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("설정 = %v\nwant %v", got, want)
	}
	if strings.TrimSpace(settings.Notice) == "" {
		t.Error("Notice 가 비었다")
	}
}

// 설계 2.3 "환경 변수는 …이다. RUSTC_BOOTSTRAP 은 두지 않는다" · S9. 깨지면 빨강: 하나를 빼거나 · 더하거나 · 값을 바꾸면.
func TestLookup_Rust의_환경_변수는_설계의_목록_그대로다(t *testing.T) {
	want := map[string]string{
		"PATH": "/opt/rust/bin:/usr/local/bin:/usr/bin:/bin", "LANG": "C.UTF-8", "HOME": "/work/tmp", "TMPDIR": "/work/tmp",
		"CARGO_HOME": "/opt/cargo-home", "CARGO_TARGET_DIR": "/work/tmp/target", "CARGO_INCREMENTAL": "0", "CARGO_NET_OFFLINE": "true",
		"CARGO_TERM_COLOR": "never", "CARGO_PROFILE_DEV_DEBUG": "0", "CARGO_PROFILE_DEV_OPT_LEVEL": "1",
	}
	entries := rustSettings(t).Environment
	got := map[string]string{}
	for _, entry := range entries {
		name, value, _ := strings.Cut(entry, "=")
		got[name] = value
	}
	if len(got) != len(entries) || !reflect.DeepEqual(got, want) {
		t.Fatalf("환경 변수 = %q\nwant %v", entries, want)
	}
}

// 깨지면 빨강: 다른 언어의 설정에 Rust 의 환경 변수 · 명령 · 이미지 · 결과의 자리를 섞으면.
func TestLookup_다른_언어의_설정에_Rust의_것이_섞이지_않는다(t *testing.T) {
	rust := rustSettings(t)
	document := []byte(startLine("cache") + testLine("works", 0, completed) + endLine("cache"))
	for _, name := range []string{"python", "javascript", "typescript", "java", "kotlin", "go"} {
		settings, ok := language.Lookup(name)
		if !ok {
			t.Fatalf("%s 를 모른다", name)
		}
		for _, entry := range settings.Environment {
			if strings.HasPrefix(entry, "CARGO") || strings.HasPrefix(entry, "RUST") || strings.Contains(entry, "/opt/rust") || strings.Contains(entry, "/opt/cargo-home") {
				t.Errorf("%s 의 환경 변수에 Rust 의 것: %q", name, entry)
			}
		}
		if settings.ImageVariable == rust.ImageVariable || reflect.DeepEqual(settings.Command, rust.Command) || settings.ResultPath == rust.ResultPath {
			t.Errorf("%s 의 이미지 · 명령 · 결과의 자리가 Rust 와 같다: %s %v %s", name, settings.ImageVariable, settings.Command, settings.ResultPath)
		}
		if results, err := settings.ReadResult(document); err == nil && len(results) != 0 {
			t.Errorf("%s 의 읽는 법이 Rust 의 결과를 읽는다: %v", name, results)
		}
	}
}

const (
	completed    = "\nrunning 1 test\ntest works ... ok\n\ntest result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out; finished in 0.00s\n\n"
	ignoredLine  = "test result: ok. 0 passed; 0 failed; 1 ignored; 0 measured; 0 filtered out; finished in 0.00s\n"
	panickedText = "\nrunning 1 test\ntest works ... FAILED\n\nfailures:\n\n---- works stdout ----\nthread 'works' panicked at src/lib.rs:4:43:\nnot yet implemented\n"
)

func startLine(target string) string {
	return fmt.Sprintf(`{"kind":"start","target":%q}`+"\n", target)
}

func endLine(target string) string { return fmt.Sprintf(`{"kind":"end","target":%q}`+"\n", target) }

func testLine(name string, exitCode int, output string) string {
	return fmt.Sprintf(`{"kind":"test","target":"cache","name":%q,"exit_code":%d,"milliseconds":7,"output":%q}`+"\n",
		name, exitCode, base64.StdEncoding.EncodeToString([]byte(output)))
}

// 설계 2.3 P3 ~ P7 "차례대로 본다"의 겹치는 자리 · 메시지. 깨지면 빨강: P4 와 P5 의 차례를 바꾸면 · 줄의 머리 대신 글 전체에서 찾으면 ·
// 그 밖의 종료 코드를 101 과 같게 읽으면 · 머리가 없을 때 출력을 싣지 않으면 · 메시지를 자르지 않으면.
func TestReadResult_규칙이_겹치는_자리와_메시지(t *testing.T) {
	cases := []struct {
		label    string
		exitCode int
		output   string
		outcome  string
		message  string
	}{
		{"건너뜀을 닮은 줄을 직접 찍은 통과", 0, ignoredLine + completed, verdict.OutcomePassed, ""},
		{"실패를 닮은 줄을 직접 찍은 통과", 0, "test result: FAILED. 0 passed; 1 failed; 0 ignored;\n" + completed, verdict.OutcomePassed, ""},
		{"출력이 비고 종료 0", 0, "", verdict.OutcomeError, ""},
		{"두 개를 돌렸다는 줄은 통과가 아니다", 0, "test result: ok. 2 passed; 0 failed; 0 ignored;\n", verdict.OutcomeError, ""},
		{"열 개를 돌렸다는 줄도 아니다", 0, "test result: ok. 11 passed; 0 failed; 0 ignored;\n", verdict.OutcomeError, ""},
		{"건너뜀의 줄이 있어도 종료 101 은 실패", 101, ignoredLine + panickedText, verdict.OutcomeFailed, "not yet implemented"},
		{"머리가 잘려 나간 실패는 출력 전체", 101, "긴 출력의 끝\n", verdict.OutcomeFailed, "긴 출력의 끝"},
		{"종료 1", 1, "끝낸 글\n", verdict.OutcomeError, "끝낸 글"},
		{"종료 137", 137, completed, verdict.OutcomeError, "137"},
		{"종료 100 은 101 이 아니다", 100, "", verdict.OutcomeError, "100"},
		{"종료 102 도 아니다", 102, "", verdict.OutcomeError, "102"},
		{"UTF-8 이 아닌 출력", 101, "\x80\xff 깨진 글\n", verdict.OutcomeFailed, "깨진 글"},
	}
	for _, testCase := range cases {
		t.Run(testCase.label, func(t *testing.T) {
			results, err := rustSettings(t).ReadResult([]byte(startLine("cache") + testLine("works", testCase.exitCode, testCase.output) + endLine("cache")))
			if err != nil || len(results) != 1 {
				t.Fatalf("results = %v, err = %v, want 하나", results, err)
			}
			if results[0].Outcome != testCase.outcome || !strings.Contains(results[0].Message, testCase.message) {
				t.Errorf("결과 = %q · %q, want %q · %q 이 든 메시지", results[0].Outcome, results[0].Message, testCase.outcome, testCase.message)
			}
			if len(results[0].Message) > verdict.MaxMessageBytes {
				t.Errorf("메시지 %d바이트, want %d 이하", len(results[0].Message), verdict.MaxMessageBytes)
			}
		})
	}
}

// 설계 2.3 P1 · P2 · P8. 깨지면 빨강: 규칙 하나를 빼면 그 줄이 오류 없이 읽힌다 · 이름을 잇는 법을 바꾸면 여러 바이너리의 사례.
func TestReadResult_여러_바이너리의_이름과_읽지_못하는_파일(t *testing.T) {
	works := testLine("순서::다시_넣으면", 0, completed)
	speed := strings.Replace(works, `"target":"cache"`, `"target":"speed"`, 1)
	results, err := rustSettings(t).ReadResult([]byte(startLine("cache") + works + endLine("cache") + startLine("speed") + speed + endLine("speed")))
	if err != nil || len(results) != 2 || results[0].Name != "cache::순서::다시_넣으면" || results[1].Name != "speed::순서::다시_넣으면" {
		t.Fatalf("results = %+v, err = %v", results, err)
	}
	for label, document := range map[string]string{
		"start 가 하나도 없음":        endLine("cache"),
		"start 의 target 이 빔":    startLine("") + endLine(""),
		"kind 가 없음":             startLine("cache") + `{"target":"cache"}` + "\n" + endLine("cache"),
		"첫 바이너리가 끝나지 않고 다음이 시작": startLine("cache") + works + startLine("speed") + speed + endLine("speed"),
		"JSON 배열":               startLine("cache") + "[]\n" + endLine("cache"),
		"도중에 잘린 마지막 줄":          startLine("cache") + works + `{"kind":"end","tar`,
	} {
		if results, err := rustSettings(t).ReadResult([]byte(document)); err == nil {
			t.Errorf("%s: 오류 없이 읽었다: %v", label, results)
		}
	}
}

// 설계 1.4 · 1.5 와 README 의 판정의 차례를 Rust 의 언어 설정으로. 깨지면 빨강: ExitCodeLowers 를 거짓으로 하면 tool_failed 의 줄 · 읽는 법을 바꾸면 나머지.
func TestConclude_Rust의_끝의_차례(t *testing.T) {
	settings := rustSettings(t)
	file := func(lines string) []byte { return []byte(startLine("cache") + lines + endLine("cache")) }
	passed := file(testLine("works", 0, completed))
	names := []string{"cache::works"}
	cases := []struct {
		label          string
		ending         verdict.Ending
		expected       []string
		status, reason string
	}{
		{"통과", verdict.Ending{Result: passed}, names, "passed", ""},
		{"통과인데 cargo 가 실패로 끝남", verdict.Ending{Result: passed, ExitCode: 101}, names, "incomplete", "tool_failed"},
		{"통과인데 종료 코드를 모름", verdict.Ending{Result: passed, ExitCode: -1}, names, "incomplete", "tool_failed"},
		{"exit(0) 한 줄", verdict.Ending{Result: file(testLine("works", 0, "running 1 test\n")), ExitCode: 0}, names, "failed", ""},
		{"빌드 실패", verdict.Ending{BuildFailed: true, ExitCode: 101}, names, "incomplete", "build_failed"},
		{"빌드 중 메모리 초과", verdict.Ending{BuildFailed: true, OOMKilled: true, ExitCode: 101}, names, "memory_exceeded", ""},
		{"빌드 중 시간 초과", verdict.Ending{BuildFailed: true, TimedOut: true, ExitCode: 137}, names, "timeout", ""},
		{"메모리 초과는 앞의 통과를 버린다", verdict.Ending{Result: passed, OOMKilled: true, ExitCode: 1}, names, "memory_exceeded", ""},
		{"결과 파일이 없음", verdict.Ending{ExitCode: 0}, names, "incomplete", "no_result"},
		{"끝나지 않은 바이너리", verdict.Ending{Result: []byte(startLine("cache") + testLine("works", 0, completed)), ExitCode: 0}, names, "incomplete", "no_result"},
		{"테스트 0개", verdict.Ending{Result: file(""), ExitCode: 0}, nil, "incomplete", "no_tests"},
		{"기대한 이름이 빠짐", verdict.Ending{Result: passed}, []string{"cache::works", "cache::other"}, "incomplete", "missing_tests"},
		{"기대하지 않은 이름", verdict.Ending{Result: file(testLine("works", 0, completed) + testLine("extra", 0, completed))}, names, "incomplete", "unexpected_tests"},
		{"건너뜀", verdict.Ending{Result: file(testLine("works", 0, ignoredLine))}, names, "incomplete", "skipped"},
	}
	for _, testCase := range cases {
		t.Run(testCase.label, func(t *testing.T) {
			ending := testCase.ending
			ending.ExitCodeLowers = settings.ExitCodeLowers
			if status, reason, _ := verdict.Conclude(ending, settings.ReadResult, testCase.expected); status != testCase.status || reason != testCase.reason {
				t.Fatalf("Conclude = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
			}
		})
	}
}
