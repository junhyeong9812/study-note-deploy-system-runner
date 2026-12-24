// 구현 전에는 컴파일되지 않는다 — go_test_json_test.go 머리의 설명과 같다.
package gocontract

import (
	"reflect"
	"strings"
	"testing"

	"runner/internal/language"
	"runner/internal/verdict"
)

// 설계 3.1 (1) "언어 설정의 새 칸" · I1 · I7 · I13 · I14. 언어 설정의 값 자체를 본다 — Conclude 의 표가 ExitCodeLowers 를 손으로 넣으면
// 언어 설정의 값을 바꿔도 통과하므로(jvmcontract 와 같은 까닭) 여기서는 Lookup 이 준 값으로 판정한다.

func goSettings(t *testing.T) language.Settings {
	t.Helper()
	if language.Go != "go" {
		t.Fatalf("language.Go = %q, want \"go\"", language.Go)
	}
	settings, ok := language.Lookup(language.Go)
	if !ok {
		t.Fatalf("language.Lookup(%q) 가 모른다고 한다", language.Go)
	}
	return settings
}

// 깨지면 빨강: 표 table 에 go 를 넣지 않으면 · 이름 · 이미지 설정 · 고정 명령 · 결과의 자리 · 표식의 자리 · 종료 코드의 칸 가운데 하나를 바꾸면.
func TestLookup_Go_언어_설정의_값(t *testing.T) {
	settings := goSettings(t)
	if settings.Name != "go" {
		t.Errorf("Name = %q, want go", settings.Name)
	}
	if settings.ImageVariable != "RUNNER_IMAGE_GO" {
		t.Errorf("ImageVariable = %q, want RUNNER_IMAGE_GO", settings.ImageVariable)
	}
	if !reflect.DeepEqual(settings.Command, []string{"runner-go-test"}) {
		t.Errorf("Command = %q, want [runner-go-test]", settings.Command)
	}
	if settings.ResultPath != "/work/tmp/result.json" {
		t.Errorf("ResultPath = %q, want /work/tmp/result.json", settings.ResultPath)
	}
	if settings.BuildFailedMarker != "/work/tmp/build-failed" {
		t.Errorf("BuildFailedMarker = %q, want /work/tmp/build-failed(다른 언어와 같은 자리)", settings.BuildFailedMarker)
	}
	if !settings.ExitCodeLowers {
		t.Errorf("ExitCodeLowers = false, want true(I13 — go test 는 패키지 하나라도 실패하면 1)")
	}
	if !settings.RunsWorkspaceExecutables {
		t.Errorf("RunsWorkspaceExecutables = false, want true(I1 — 테스트 바이너리를 작업 자리에 만들어 실행한다)")
	}
	if strings.TrimSpace(settings.Notice) == "" || settings.RejectedPaths == nil || settings.ReadResult == nil {
		t.Errorf("Notice · RejectedPaths · ReadResult 가 비었다")
	}
}

// I1: 작업 볼륨의 noexec 를 가르는 칸은 Go 와 Rust(P7-5b)에서만 참이다.
// 깨지면 빨강: 다른 언어의 칸을 참으로 하면 · Go · Rust 의 칸을 거짓으로 하면.
func TestLookup_작업_자리의_실행_파일을_돌리는_언어는_Go와_Rust뿐이다(t *testing.T) {
	want := []string{"go", "java", "javascript", "kotlin", "python", "rust", "typescript"}
	if got := language.Names(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Names() = %v, want %v", got, want)
	}
	for _, name := range want {
		settings, _ := language.Lookup(name)
		if want := name == "go" || name == "rust"; settings.RunsWorkspaceExecutables != want {
			t.Errorf("%s: RunsWorkspaceExecutables = %v, want %v", name, settings.RunsWorkspaceExecutables, want)
		}
	}
}

// I7 · 설계 3.1 (1) "Go 의 동작을 바꾸는 값은 이미지에 기대지 않고 여기에 전부 적는다" · 4.1 "환경 변수 — 환경은 언어 설정의 고정 목록 + 이미지의 ENV 뿐".
// 깨지면 빨강: 목록에서 GOFLAGS= · GOPROXY=off · GOTOOLCHAIN=local · CGO_ENABLED=0 · GOWORK=off · GOENV=off · GOCACHE 의 자리 가운데 하나를 빼거나 바꾸면 ·
// 호스트의 값(RUNNER_*)을 넘기면.
func TestLookup_Go의_환경_변수는_언어_설정이_전부_정한다(t *testing.T) {
	settings := goSettings(t)
	values := map[string]string{}
	for _, entry := range settings.Environment {
		key, value, found := strings.Cut(entry, "=")
		if !found {
			t.Errorf("환경 변수 %q 에 = 가 없다", entry)
			continue
		}
		if _, seen := values[key]; seen {
			t.Errorf("환경 변수 %s 가 두 번 든다", key)
		}
		if strings.HasPrefix(key, "RUNNER_") || strings.HasPrefix(key, "BLACKBOX_") {
			t.Errorf("호스트의 값 %s 를 넘긴다", key)
		}
		values[key] = value
	}
	want := map[string]string{
		"GOCACHE":     "/work/tmp/gocache",
		"GOTOOLCHAIN": "local",
		"GOPROXY":     "off",
		"GOFLAGS":     "",
		"GOWORK":      "off",
		"GOENV":       "off",
		"GOTELEMETRY": "off",
		"GOSUMDB":     "off",
		"CGO_ENABLED": "0",
		"HOME":        "/work/tmp",
		"TMPDIR":      "/work/tmp",
		"LANG":        "C.UTF-8",
	}
	for key, wantValue := range want {
		value, present := values[key]
		if !present {
			t.Errorf("환경 변수 %s 가 없다(이미지의 ENV 에 기대지 않고 언어 설정이 정해야 한다)", key)
		} else if value != wantValue {
			t.Errorf("%s=%q, want %q", key, value, wantValue)
		}
	}
	if !strings.HasPrefix(values["PATH"], "/usr/local/go/bin:") {
		t.Errorf("PATH=%q, want /usr/local/go/bin 으로 시작", values["PATH"])
	}
}

// 언어 설정의 읽는 법이 Go 의 것이다(JUnit 의 읽는 법이 아니다): 같은 결과 파일을 go 의 설정으로 읽으면 Go 의 이름 꼴.
// 깨지면 빨강: ReadResult 를 다른 언어의 읽는 법으로 두면(JUnit 으로는 이 파일을 읽지 못한다).
func TestLookup_Go의_읽는_법은_go_test_json이다(t *testing.T) {
	results, err := goSettings(t).ReadResult(readFixture(t, "solution.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	expectNameOutcomes(t, results, []nameOutcome{
		{"lru::TestCacheEvictsOldest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_one", verdict.OutcomePassed},
		{"lru::TestCacheGetMovesToNewest::capacity_two", verdict.OutcomePassed},
	})
}

var solutionNames = []string{
	"lru::TestCacheEvictsOldest", "lru::TestCacheGetMovesToNewest",
	"lru::TestCacheGetMovesToNewest::capacity_one", "lru::TestCacheGetMovesToNewest::capacity_two",
}

// I13 · I14 · 설계 (자)-9 · (자)-10: 끝의 차례를 Go 의 언어 설정(종료 코드를 본다 · 읽는 법)으로.
// 깨지면 빨강: 언어 설정의 ExitCodeLowers 를 거짓으로 → "TestMain 의 os.Exit(3)" · "결과를 지어 쓰고 부모를 죽임" 줄 · 읽는 법을 바꾸면 이름 · 오류의 줄.
func TestConclude_Go의_끝의_차례(t *testing.T) {
	settings := goSettings(t)
	solution := readFixture(t, "solution.jsonl")
	cases := []struct {
		label          string
		ending         verdict.Ending
		expected       []string
		status, reason string
	}{
		{"전부 통과 · 종료 코드 0 — passed", verdict.Ending{Result: solution, ExitCode: 0}, solutionNames, verdict.StatusPassed, ""},
		{"전부 통과 · baseline — passed", verdict.Ending{Result: solution, ExitCode: 0}, nil, verdict.StatusPassed, ""},
		{"TestMain 이 테스트 뒤 os.Exit(3)(종료 코드 1 — 실측) — tool_failed", verdict.Ending{Result: readFixture(t, "testmain-exit.jsonl"), ExitCode: 1}, solutionNames, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"결과를 지어 쓰고 부모를 죽임(종료 코드 137 — (자)-10) — tool_failed", verdict.Ending{Result: solution, ExitCode: 137}, solutionNames, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"종료 코드를 모름(-1) — tool_failed", verdict.Ending{Result: solution, ExitCode: -1}, nil, verdict.StatusIncomplete, verdict.ReasonToolFailed},
		{"빌드 실패(표식 · 결과 파일 없음) — build_failed", verdict.Ending{BuildFailed: true, ExitCode: 1}, solutionNames, verdict.StatusIncomplete, verdict.ReasonBuildFailed},
		{"빌드 도중 컨테이너의 상한(OOMKilled · 표식 있음 — (자)-9) — memory_exceeded", verdict.Ending{OOMKilled: true, BuildFailed: true, ExitCode: 1}, nil, verdict.StatusMemoryExceeded, ""},
		{"빌드 도중 시간 초과 — timeout", verdict.Ending{TimedOut: true, BuildFailed: true, ExitCode: 137}, nil, verdict.StatusTimeout, ""},
		{"표식이 있어도 결과 파일이 있으면 결과대로", verdict.Ending{BuildFailed: true, Result: solution, ExitCode: 0}, solutionNames, verdict.StatusPassed, ""},
		{"init 의 패닉(테스트 없는 패키지의 fail) — no_result", verdict.Ending{Result: readFixture(t, "init-panic.jsonl"), ExitCode: 1}, solutionNames, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"패키지 하나만 init 패닉(C23) — no_result", verdict.Ending{Result: readFixture(t, "mixed-packages.jsonl"), ExitCode: 1}, nil, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"go 가 도중에 죽음(C25) — no_result", verdict.Ending{Result: readFixture(t, "crashed-go.jsonl"), ExitCode: 2}, nil, verdict.StatusIncomplete, verdict.ReasonNoResult},
		{"지어 찍은 --- PASS 와 진짜 결과(C7) — duplicate_tests", verdict.Ending{Result: readFixture(t, "forged-duplicate.jsonl"), ExitCode: 1}, solutionNames, verdict.StatusIncomplete, verdict.ReasonDuplicateTests},
		{"테스트 0개(no tests to run) — no_tests", verdict.Ending{Result: readFixture(t, "no-tests.jsonl"), ExitCode: 0}, nil, verdict.StatusIncomplete, verdict.ReasonNoTests},
		{"결과 파일 없이 0 으로 끝남 — no_result", verdict.Ending{ExitCode: 0}, solutionNames, verdict.StatusIncomplete, verdict.ReasonNoResult},
	}
	for _, testCase := range cases {
		t.Run(testCase.label, func(t *testing.T) {
			ending := testCase.ending
			ending.ExitCodeLowers = settings.ExitCodeLowers
			status, reason, _ := verdict.Conclude(ending, settings.ReadResult, testCase.expected)
			if status != testCase.status || reason != testCase.reason {
				t.Fatalf("Conclude = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
			}
		})
	}
}
