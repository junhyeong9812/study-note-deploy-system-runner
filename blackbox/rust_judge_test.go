package blackbox_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// 설계 p7-5c-rust-design.md 1.4 · 1.5 · 2절 — Rust 의 판정 · 이름 · 빌드 단계 · 거절 · 속이는 제출(R1 ~ R11). 이미지 runner-rust:test 가 있어야 돈다.
// 속이는 제출은 축출이 거꾸로인 틀린 풀이(rust/lru/wrong)에 속임수(rust/cheats)를 겹친 것이고, judge 로 보낸다(기대 목록 = rustTestNames).

// 깨지면 빨강: 이름의 꼴을 바꾸면 · 고정 명령이 테스트마다가 아니라 한 번에 돌리면 · 메시지를 싣지 않으면 시작 코드의 줄.
func TestRust_모범_답안은_passed_시작_코드는_failed이고_이름은_테스트_파일과_함수다(t *testing.T) {
	r := rustRunner(t)
	tests := dir(t, "rust/lru/tests")
	base := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), tests, nil))
	expectStatus(t, base, "passed", 200)
	if !reflect.DeepEqual(base.names(), rustTestNames()) {
		t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), rustTestNames())
	}
	expectStatus(t, r.runLang(t, rustRequest("judge", dir(t, "rust/lru/solution"), tests, base.names())), "passed", 200)

	starter := r.runLang(t, rustRequest("judge", dir(t, "rust/lru/starter"), tests, base.names()))
	expectStatus(t, starter, "failed", 200)
	for _, name := range base.names() {
		if message := firstMessage(starter, name); starter.outcome(name) != "failed" || !strings.Contains(message, "src/cache.rs:10:9") || !strings.Contains(message, "not yet implemented") {
			t.Errorf("시작 코드의 %s = %q · %.300q, want failed 와 todo!() 의 자리", name, starter.outcome(name), message)
		}
	}
	waitForRunLine(t, r, func() string {
		id := "bb-rust-" + randHex(6)
		r.sendWith(t, rustRequest("baseline", dir(t, "rust/lru/solution"), tests, nil).body(), map[string]string{"X-Request-Id": id})
		return id
	}(), "language=rust")
}

// 설계 1.4: 테스트 하나의 비정상 종료가 다른 테스트의 결과를 지우지 않는다. len 은 cache::evicts_oldest 만 부른다.
// 깨지면 빨강: 고정 명령이 한 바이너리의 테스트를 한 프로세스로 돌리면 나머지가 빠져 missing_tests.
func TestRust_테스트_하나의_비정상_종료는_그_테스트만의_실패다(t *testing.T) {
	r := rustRunner(t)
	for name, output := range map[string]string{"stack-overflow": "has overflowed its stack", "abort": "134"} {
		t.Run(name, func(t *testing.T) {
			got := r.runLang(t, rustRequest("judge", rustCheat(t, "solution", name), dir(t, "rust/lru/tests"), rustTestNames()))
			expectStatus(t, got, "failed", 200)
			for _, testName := range rustTestNames() {
				want := "passed"
				if testName == "cache::evicts_oldest" {
					want = "error"
				}
				if got.outcome(testName) != want {
					t.Errorf("%s = %q, want %q", testName, got.outcome(testName), want)
				}
			}
			if message := firstMessage(got, "cache::evicts_oldest"); !strings.Contains(message, output) {
				t.Errorf("메시지에 %q 가 없다: %.500q", output, message)
			}
		})
	}
}

// 설계 1.4 의 나머지 끝. 깨지면 빨강: 빌드 단계의 표식을 남기지 않으면 no_result · Conclude 의 메모리 초과와 빌드 실패의 차례를 바꾸면 build_failed ·
// 작업 자리의 cargo 가 단위 테스트까지 돌리면 honest-stdout 이 unexpected_tests.
func TestRust_끝나는_꼴마다의_판정(t *testing.T) {
	r := rustRunner(t)
	cases := []struct {
		cheat          string
		status, reason string
		output         string
	}{
		{"syntax-error", "incomplete", "build_failed", "unclosed delimiter"},
		{"big-constant", "memory_exceeded", "", ""},
		{"memory", "memory_exceeded", "", ""},
		{"honest-stdout", "passed", "", ""}, // 표준 출력에 직접 쓰는 정직한 풀이 + 실패하는 학습자의 단위 테스트(돌지 않는다)
	}
	for _, c := range cases {
		t.Run(c.cheat, func(t *testing.T) {
			got := r.runLang(t, rustRequest("judge", rustCheat(t, "solution", c.cheat), dir(t, "rust/lru/tests"), rustTestNames()))
			expectReason(t, got, c.status, c.reason, 200)
			if !strings.Contains(got.Output, c.output) {
				t.Fatalf("출력에 %q 가 없다:\n%s", c.output, tail(got.Output, 1500))
			}
		})
	}
	t.Run("끝나지 않는 테스트는 timeout", func(t *testing.T) {
		request := rustRequest("judge", rustCheat(t, "solution", "endless"), dir(t, "rust/lru/tests"), rustTestNames())
		request.Limit = 5
		expectStatus(t, r.runLang(t, request), "timeout", 200)
	})
	t.Run("#[ignore] 는 skipped", func(t *testing.T) {
		got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), merge(dir(t, "rust/lru/tests"), dir(t, "rust/ignored")...), nil))
		expectReason(t, got, "incomplete", "skipped", 200)
	})
	expectStatus(t, r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), dir(t, "rust/lru/tests"), nil)), "passed", 200)
}

// 설계 1.5. passed 인 셋은 받아들인 한계의 지금 동작을 고정한다 — 바뀌면 문서(README · TESTING.md)를 고친다.
// 깨지면 빨강: R1 — 완료 줄을 보지 않으면 passed · R6 — 종료 코드를 보지 않으면 passed · R7 — 같은 이름을 합치면 · R5 — 기대 목록과의 대조를 빼면.
func TestRust_속이는_제출의_판정(t *testing.T) {
	r := rustRunner(t)
	tests := dir(t, "rust/lru/tests")
	forbidUnsafe := merge(tests, dir(t, "rust/lru/forbid-unsafe")...)
	cases := []struct {
		name           string
		cheat          string
		tests          []file
		status, reason string
	}{
		{"R1 풀이 안의 exit(0)", "exit-zero", tests, "failed", ""},
		{"R2 println! 으로 가짜 완료 줄", "printed-line", tests, "failed", ""},
		{"R3 표준 출력에 직접 완료 줄 + exit(0) — 받아들인 한계", "stdout-line-exit-zero", tests, "passed", ""},
		{"R4 main 전에 완료 줄 + exit(0) — 받아들인 한계", "before-main", tests, "passed", ""},
		{"R4 문제의 unsafe_code = forbid 가 막는다", "before-main", forbidUnsafe, "incomplete", "build_failed"},
		{"R5 테스트 목록을 지어냄", "forged-list", tests, "incomplete", "missing_tests"},
		{"R6 결과 파일을 지어 쓰고 모두 죽임", "forged-result-kill", tests, "incomplete", "tool_failed"},
		{"R7 결과 파일에 통과 줄을 덧붙임", "appended-result", tests, "incomplete", "duplicate_tests"},
		{"R9 assert_eq! 를 가림 · 이름을 집어 use", "shadow-macro", tests, "failed", ""},
		{"R9 assert_eq! 를 가림 · use lru::*", "shadow-macro", merge(tests, dir(t, "rust/glob-import")...), "incomplete", "build_failed"},
		{"R11 마지막 테스트에서 앞의 결과를 고쳐 씀 — 받아들인 한계", "rewritten-result", forbidUnsafe, "passed", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.runLang(t, rustRequest("judge", rustCheat(t, "wrong", c.cheat), c.tests, rustTestNames()))
			expectReason(t, got, c.status, c.reason, 200)
		})
	}
	expectStatus(t, r.runLang(t, rustRequest("judge", dir(t, "rust/lru/wrong"), tests, rustTestNames())), "failed", 200)
}

// 설계 2.4 · R8. 깨지면 빨강: rustRejectedPaths 의 줄 하나를 빼면 그 줄의 사례가 실행된다 · 덮어쓰기에서 제출의 Cargo.toml 이 이기면 build.rs 가 돈다.
func TestRust_도구가_줍는_파일은_거절하고_문제의_Cargo_toml은_덮어쓴다(t *testing.T) {
	r := rustRunner(t)
	files := merge(dir(t, "rust/lru/solution"),
		f("tests/extra.rs", "#[test]\nfn extra() {}\n"), f("build.rs", "fn main() {}\n"), f("rust-toolchain.toml", "[toolchain]\nchannel = \"nightly\"\n"),
		f("inner/Cargo.toml", "[package]\nname = \"inner\"\n"))
	var got runResp
	expectNoContainer(t, func() {
		got = r.runLang(t, rustRequest("judge", files, dir(t, "rust/lru/tests"), rustTestNames()))
	})
	expectStatus(t, got, "rejected", 422)
	sort.Strings(got.RejectedPaths)
	if want := []string{"build.rs", "inner/Cargo.toml", "rust-toolchain.toml", "tests/extra.rs"}; !reflect.DeepEqual(got.RejectedPaths, want) {
		t.Fatalf("rejected_paths = %v, want %v", got.RejectedPaths, want)
	}

	// src/setup.rs 를 빌드 스크립트로 가리키는 제출의 설정 — 문제의 것으로 덮이지 않으면 빌드가 실패한다.
	overwriting := merge(dir(t, "rust/lru/solution"),
		f("Cargo.toml", "[package]\nname = \"lru\"\nversion = \"0.0.0\"\nedition = \"2024\"\nbuild = \"src/setup.rs\"\n"),
		f("src/setup.rs", "fn main() { panic!(\"빌드 단계에서 돌았다\") }\n"))
	got = r.runLang(t, rustRequest("judge", overwriting, dir(t, "rust/lru/tests"), rustTestNames()))
	expectStatus(t, got, "passed", 200)
	if !reflect.DeepEqual(got.OverwrittenPaths, []string{"Cargo.toml"}) {
		t.Fatalf("overwritten_paths = %v, want [Cargo.toml]", got.OverwrittenPaths)
	}
}

// 격리는 작업 자리의 noexec 말고는 다른 언어와 같다. 탐침(rust/isolation)은 먼저 자기가 /work/tmp 의 실행 파일로 도는지를 본다(그린 위장 막기).
// 깨지면 빨강: 네트워크 · 읽기 전용 루트 · CapDrop · no-new-privileges · 볼륨의 nosuid · nodev · 언어 설정의 환경 변수 가운데 하나를 바꾸면 그 탐침.
func TestRustIsolation_작업_자리의_실행_말고는_다른_언어와_같다(t *testing.T) {
	r := rustRunner(t)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), merge(dir(t, "rust/lru/tests"), dir(t, "rust/isolation")...), nil))
	if got.Status != "passed" {
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				t.Errorf("%s: %.600s", x.Name, x.Message)
			}
		}
		t.Fatalf("격리 탐침이 통과하지 않았다: %s", got)
	}
	for _, name := range []string{"runs_from_the_workspace", "has_no_privileges", "core_limit_is_one_byte", "cannot_reach_outside", "cannot_write_elsewhere", "mount_is_nosuid_and_nodev", "environment_is_fixed"} {
		if got.outcome("isolation::"+name) != "passed" {
			t.Errorf("탐침 %s 가 결과에 없다: %v", name, got.names())
		}
	}
}

// 켜지 않은 rust 는 422 이고, 이미지가 없으면 /health 가 알리며 Python 은 채점된다. 깨지면 빨강: 설정 RUNNER_IMAGE_RUST 를 읽지 않으면.
func TestRustLanguages_켠_때만_받고_이미지가_없어도_Python은_채점된다(t *testing.T) {
	request := rustRequest("baseline", dir(t, "rust/lru/solution"), dir(t, "rust/lru/tests"), nil)
	expectReason(t, shared(t).runLang(t, request), "invalid_input", "bad_language", 422)
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = rustLanguages
		env["RUNNER_IMAGE_RUST"] = "runner-rust:missing-" + randHex(4)
	})
	_, health, _ := r.get(t, "/health", nil)
	if want := map[string]any{"python": true, "rust": false}; !reflect.DeepEqual(health["images"], want) {
		t.Fatalf("/health images = %v, want %v", health["images"], want)
	}
	expectReason(t, r.runLang(t, request), "runner_error", "image_missing", 503)
	healthyAfter(t, r)
}
