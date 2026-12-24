package blackbox_test

import (
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// 구현을 보지 않고 설계 p7-5c-rust-design.md(1.3 · 1.4 · 2절 · 5절 S1 ~ S9)와 명세의 격리 · 판정에서 쓴 테스트. rust_judge_test.go 가 보지 않는 것만 둔다.
// 컨테이너를 세는 테스트는 나란히 돌리지 않는다(이 PC 의 모든 러너의 것을 센다). 나머지는 저마다 러너를 띄워 나란히 돈다.

// rustProblem 은 빌드 설정(Cargo.toml · Cargo.lock)에 testdata/rust/<name> 의 테스트 파일만 더한 문제.
func rustProblem(t *testing.T, name string, extra ...file) []file {
	t.Helper()
	var settings []file
	for _, entry := range dir(t, "rust/lru/tests") {
		if strings.HasPrefix(entry.Path, "Cargo.") {
			settings = append(settings, entry)
		}
	}
	if len(settings) != 2 {
		t.Fatalf("전제: rust/lru/tests 의 Cargo.toml · Cargo.lock 이 %d개", len(settings))
	}
	if name != "" {
		settings = merge(settings, dir(t, "rust/"+name)...)
	}
	return merge(settings, extra...)
}

func without(files []file, path string) []file {
	var kept []file
	for _, entry := range files {
		if entry.Path != path {
			kept = append(kept, entry)
		}
	}
	return kept
}

func expectOutcomes(t *testing.T, got runResp, want map[string]string) {
	t.Helper()
	for name, outcome := range want {
		if got.outcome(name) != outcome {
			t.Errorf("%s = %q, want %q · %.300q", name, got.outcome(name), outcome, firstMessage(got, name))
		}
	}
	if len(got.Tests) != len(want) {
		t.Errorf("결과 %d개(%v), want %d", len(got.Tests), got.names(), len(want))
	}
}

// 설계 1.4 · 2.2 · 2.3 P2 · P4 · 3.2. 깨지면 빨강: --exact 없이 돌리면 works 가 works_twice 까지 돌아 완료 줄이 "1 passed" 가 아니다 · 건너뜀의 줄을
// 통과의 줄보다 먼저 보면 · 테스트가 없는 파일을 오류로 만들면 · 이름의 유니코드를 깨뜨리면.
func TestRustContract_정직한_테스트의_꼴은_모두_passed이고_이름이_그대로다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	want := []string{
		"folder::in_a_folder",
		"shapes::ignores_the_panic_of_another_thread", "shapes::panics_with_any_message", "shapes::panics_with_the_expected_message",
		"shapes::prints_lines_like_the_harness", "shapes::returns_ok", "shapes::returns_ok_with_question_mark",
		"shapes::works", "shapes::works::works", "shapes::works::깊은_자리::café", "shapes::works::깊은_자리::한글_이름", "shapes::works_twice",
		"shapes::writes_bytes_that_are_not_utf8_directly", "shapes::writes_lines_like_the_harness_directly",
	}
	sort.Strings(want)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "honest"), nil))
	if !reflect.DeepEqual(got.names(), want) {
		t.Errorf("이름 = %v\nwant %v", got.names(), want)
	}
	expectStatus(t, got, "passed", 200)
	expectStatus(t, r.runLang(t, rustRequest("judge", dir(t, "rust/lru/solution"), rustProblem(t, "honest"), want)), "passed", 200)
}

// 설계 1.4 "println! 40만 줄 뒤 실패" · 2.2 "테스트마다 4KiB 만". 깨지면 빨강: 붙잡힌 완료 줄을 믿으면 · 출력의 앞을 남기면 · #[should_panic] 의 실패를 통과로 읽으면.
func TestRustContract_틀린_답은_테스트마다_failed이고_까닭이_실린다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "mistakes"), nil))
	if got.Status == "passed" || got.code != 200 {
		t.Errorf("status = %q (HTTP %d)", got.Status, got.code)
	}
	expectOutcomes(t, got, map[string]string{
		"mistakes::passes": "passed", "mistakes::skipped": "skipped", "mistakes::returns_err": "failed", "mistakes::compares_values": "failed",
		"mistakes::does_not_panic": "failed", "mistakes::panics_with_another_message": "failed",
		"mistakes::prints_the_passing_line_then_fails": "failed", "mistakes::prints_a_lot_then_fails": "failed",
	})
	for name, text := range map[string]string{
		"returns_err": "잔액이 모자라다", "compares_values": "7654321", "prints_the_passing_line_then_fails": "그래도 틀렸다", "prints_a_lot_then_fails": "많이 찍고 틀렸다",
	} {
		message := firstMessage(got, "mistakes::"+name)
		if !strings.Contains(message, text) || len(message) > 4096 || !utf8.ValidString(message) {
			t.Errorf("%s 의 메시지(%d바이트)에 %q 가 없거나 4KiB 를 넘거나 깨졌다: %.300q", name, len(message), text, message)
		}
	}
}

// 설계 S4 · S5 · 2.3 P3 · P6 · P7. 깨지면 빨강: 한 바이너리의 테스트를 한 프로세스로 돌리면 뒤의 것이 빠진다 · 종료 0 만으로 통과시키면 f · 그 밖의 코드를 통과나 빠짐으로 다루면.
func TestRustContract_어떻게_끝나도_앞과_뒤의_테스트는_제_결과를_남긴다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "endings"), nil))
	expectStatus(t, got, "failed", 200)
	expectOutcomes(t, got, map[string]string{
		"endings::a_passes_first": "passed", "endings::b_panics": "failed", "endings::c_aborts": "error", "endings::d_overflows_the_stack": "error",
		"endings::e_panics_while_panicking": "error", "endings::f_exits_with_zero": "error", "endings::g_exits_with_three": "error",
		"endings::h_reads_a_wrong_address": "error", "endings::i_is_killed": "error", "endings::z_passes_last": "passed",
	})
}

// 설계 2.2 "Go 의 L7(많이 찍으면 no_result)이 사실상 사라진다". 깨지면 빨강: 출력 전체를 결과 파일에 적으면 1MiB 를 넘어 no_result.
func TestRustContract_많이_찍는_정직한_풀이도_passed다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "chatty"), nil))
	expectStatus(t, got, "passed", 200)
	if len(got.Tests) != 81 {
		t.Fatalf("테스트 %d개, want 81", len(got.Tests))
	}
}

// 설계 1.3 · 1.4 의 빌드 실패. 깨지면 빨강: 표식을 남기지 않으면 no_result · 컴파일러의 글을 출력에 싣지 않으면 · 네트워크로 받으려 하면 까닭이 달라진다.
func TestRustContract_빌드가_실패하면_build_failed이고_까닭이_출력에_실린다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	solution := dir(t, "rust/lru/solution")
	problem := rustProblem(t, "", f("tests/works.rs", "use lru::Cache;\n\n#[test]\nfn works() {\n    assert_eq!(Cache::<i32, i32>::new(1).len(), 0);\n}\n"))
	library := "mod cache;\npub use cache::Cache;\npub(crate) fn on_new() {}\npub(crate) fn on_len() {}\n"
	withLibrary := func(before, after string) []file { return merge(solution, f("src/lib.rs", before+library+after)) }
	const package_ = "[package]\nname = \"lru\"\nversion = \"0.0.0\"\nedition = \"2024\"\nbuild = false\n"
	cases := []struct {
		label  string
		files  []file
		tests  []file
		output []string
	}{
		{"타입 오류", withLibrary("", "pub fn wrong() -> i32 { \"글\" }\n"), problem, []string{"error[E0308]", "src/lib.rs:5"}},
		{"빌림 오류", withLibrary("", "pub fn wrong() -> usize { let text = String::new(); drop(text); text.len() }\n"), problem, []string{"error[E0382]", "src/lib.rs:5"}},
		{"테스트가 부르는 이름이 없음", merge(solution, f("src/lib.rs", "pub struct Other;\n")), problem, []string{"error[E0432]", "tests/works.rs:1"}},
		{"nightly 의 기능", withLibrary("#![feature(test)]\n", ""), problem, []string{"error[E0554]"}},
		{"절차 매크로 crate 로 바꿈", withLibrary("#![crate_type = \"proc-macro\"]\n", "#[proc_macro]\npub fn runs_in_the_compiler(input: proc_macro::TokenStream) -> proc_macro::TokenStream { input }\nextern crate proc_macro;\n"), problem, []string{"proc-macro"}},
		{"끝나지 않는 상수 계산", withLibrary("", "pub const ENDLESS: u64 = { let mut number = 0u64; loop { number = number.wrapping_add(1); } };\n"), problem, []string{"src/lib.rs"}},
		{"Cargo.lock 이 없음", solution, without(problem, "Cargo.lock"), []string{"--locked"}},
		{"Cargo.toml 이 없음", solution, without(problem, "Cargo.toml"), []string{"Cargo.toml"}},
		{"외부 crate", solution, merge(problem, f("Cargo.toml", package_+"[dependencies]\nserde = \"1\"\n")), []string{"serde"}},
		{"테스트 파일이 없음", solution, rustProblem(t, ""), nil},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			got := r.runLang(t, rustRequest("baseline", c.files, c.tests, nil))
			expectReason(t, got, "incomplete", "build_failed", 200)
			if len(got.Tests) != 0 {
				t.Errorf("빌드가 실패했는데 결과가 있다: %v", got.names())
			}
			for _, text := range c.output {
				if !strings.Contains(got.Output, text) {
					t.Errorf("출력에 %q 가 없다:\n%s", text, tail(got.Output, 1500))
				}
			}
		})
	}
	expectStatus(t, r.runLang(t, rustRequest("baseline", solution, problem, nil)), "passed", 200)
}

// 설계 2.4 "거절하지 않는 것은 …" · "src/build.rs 는 평범한 모듈". 자동 대상에는 컴파일되지 않는 글을 두어, 받을 뿐 아니라 건드리지 않는지 본다.
// 깨지면 빨강: 이웃 이름까지 거절하면 rejected · 통합 테스트만 고르지 않고 모든 대상을 빌드하면 문제가 자동 대상을 끄지 않은 쪽이 build_failed.
func TestRustContract_거절하는_이름의_이웃은_받고_채점에_영향이_없다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	broken := "이것은 Rust 가 아니다\n"
	files := merge(dir(t, "rust/lru/solution"),
		f("src/lib.rs", "mod build;\nmod cache;\nmod tests;\npub use cache::Cache;\npub(crate) fn on_new() { build::prepare() }\npub(crate) fn on_len() { tests::prepare() }\n"),
		f("src/build.rs", "pub fn prepare() {}\n"), f("src/tests/mod.rs", "pub fn prepare() {}\n"),
		f("src/main.rs", broken), f("src/bin/tool.rs", broken), f("examples/show.rs", broken), f("benches/speed.rs", broken),
		f("inner/build.rs", broken), f("src/Cargo.toml.orig", broken), f("src/rust-toolchain.rs", broken))
	got := r.runLang(t, rustRequest("judge", files, dir(t, "rust/lru/tests"), rustTestNames()))
	expectStatus(t, got, "passed", 200)
	if len(got.RejectedPaths)+len(got.OverwrittenPaths) != 0 {
		t.Fatalf("rejected_paths = %v · overwritten_paths = %v, want 빔", got.RejectedPaths, got.OverwrittenPaths)
	}

	// 문제의 Cargo.toml 이 자동 대상을 끄지 않아도 실행 파일은 돌지 않고, 예제와 벤치마크는 컴파일하지 않는다.
	open := merge(dir(t, "rust/lru/tests"), f("Cargo.toml", "[package]\nname = \"lru\"\nversion = \"0.0.0\"\nedition = \"2024\"\nbuild = false\n"))
	files = merge(dir(t, "rust/lru/solution"), f("src/main.rs", "fn main() { panic!(\"실행 파일이 돌았다\") }\n\n#[test]\nfn not_collected() {}\n"),
		f("examples/show.rs", broken), f("benches/speed.rs", broken))
	expectStatus(t, r.runLang(t, rustRequest("judge", files, open, rustTestNames())), "passed", 200)
}

// 설계 S2 · 1.5 끝 · 명세 §2 · §5 · §14. 깨지면 빨강: 상한 · 네트워크 · 읽기 전용 루트 · 제출물의 소유 가운데 하나를 풀면 그 탐침.
func TestRustIsolation_상한과_작업_자리의_실행_파일도_격리_안이다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	got := r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "probes"), nil))
	want := map[string]string{}
	for _, name := range []string{
		"resource_limits", "only_loopback_exists", "docker_socket_is_absent", "work_has_only_source_and_temporary", "root_is_read_only", "submitted_files_cannot_be_changed",
		"helper", "executable_in_workspace_cannot_reach_outside", "executable_in_workspace_cannot_write_elsewhere", "processes_are_limited", "workspace_size_is_limited",
	} {
		want["probes::"+name] = "passed"
	}
	expectOutcomes(t, got, want)
	expectStatus(t, got, "passed", 200)
}

// processOnHost 는 표지를 인자로 가진 프로세스가 이 PC 에 있는가(컨테이너 안의 프로세스도 호스트에서 보인다).
func processOnHost(trace string) bool { return exec.Command("pgrep", "-f", trace).Run() == nil }

func traceProblem(t *testing.T, name, trace, seconds string) []file {
	t.Helper()
	return rustProblem(t, name, f("tests/trace.txt", trace), f("tests/seconds.txt", seconds))
}

// 명세 §2 "제출마다 새 컨테이너" · "끝나면 컨테이너와 그 파일을 남기지 않는다". 깨지면 빨강: 작업 볼륨이나 컨테이너를 다시 쓰면 · 호스트의 PID · IPC 를 나눠 쓰면 ·
// 뒤에 남긴 프로세스가 있을 때 컨테이너를 지우지 않으면.
func TestRustIsolation_다른_실행의_자료와_프로세스가_보이지_않고_남지도_않는다(t *testing.T) {
	r := rustRunner(t)
	newNow := namedBaseline(t)
	solution := dir(t, "rust/lru/solution")

	finished := "trace-" + randHex(8)
	expectStatus(t, r.runLang(t, rustRequest("baseline", solution, traceProblem(t, "trace-writer", finished, "1"), nil)), "passed", 200)
	if processOnHost(finished) {
		t.Errorf("응답한 뒤에도 테스트가 띄운 프로세스가 남아 있다")
	}
	waitNamedZero(t, newNow, 5*time.Second, 0, "끝난 실행")
	expectStatus(t, r.runLang(t, rustRequest("baseline", solution, traceProblem(t, "trace-reader", finished, "0"), nil)), "passed", 200)

	// 지금 도는 다른 실행 — 러너 하나는 하나만 받으므로 다른 러너로 띄운다.
	other := rustRunner(t)
	running := "trace-" + randHex(8)
	body := rustRequest("baseline", solution, traceProblem(t, "trace-writer", running, "20"), nil).body()
	done := make(chan runResp, 1)
	go func() { done <- other.send(t, body) }()
	waitFor(t, 40*time.Second, "다른 실행의 프로세스가 돈다", func() bool { return processOnHost(running) })
	got := r.runLang(t, rustRequest("baseline", solution, traceProblem(t, "trace-reader", running, "0"), nil))
	if !processOnHost(running) {
		t.Errorf("전제: 찾는 동안 다른 실행이 이미 끝났다")
	}
	expectStatus(t, got, "passed", 200)
	expectStatus(t, <-done, "passed", 200)
	waitNamedZero(t, newNow, 5*time.Second, 0, "나란한 두 실행")
}

// 설계 1.4 · 2.5("먼저 끝난 테스트의 결과도 남지 않는다") · 명세 §14 "어떤 끝에서도 그 컨테이너를 지운다".
// 깨지면 빨강: 시간 · 메모리 초과의 실행을 지우지 않으면 · 앞의 통과를 결과로 실으면 · 상한에 걸린 뒤 러너가 다음 요청을 받지 못하면.
func TestRustCleanup_시간_메모리_초과와_끝없는_출력_뒤에도_남는_것이_없다(t *testing.T) {
	r := rustRunner(t)
	newNow := namedBaseline(t)
	problem := func(body string) []file {
		return rustProblem(t, "", f("tests/limits.rs", "#[test]\nfn a_passes_first() {}\n\n#[test]\nfn b_never_ends() {\n"+body+"\n}\n"))
	}
	cases := []struct{ label, body, status string }{
		{"끝나지 않음", "    loop { std::hint::black_box(0); }", "timeout"},
		{"끝없는 출력", "    use std::io::Write;\n    loop { let _ = std::io::stdout().write_all(&[b'x'; 65536]); }", "timeout"},
		{"메모리를 끝없이 씀", "    let mut blocks = Vec::new();\n    loop { blocks.push(std::hint::black_box(vec![1u8; 1 << 20])); }", "memory_exceeded"},
	}
	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			request := rustRequest("baseline", dir(t, "rust/lru/solution"), problem(c.body), nil)
			if c.status == "timeout" {
				request.Limit = 5
			}
			got := r.runLang(t, request)
			expectStatus(t, got, c.status, 200)
			if len(got.Tests) != 0 {
				t.Errorf("결과가 실렸다: %v", got.names())
			}
			if len(got.Output) > 64<<10 {
				t.Errorf("output = %d바이트, want 64KiB 이하", len(got.Output))
			}
			waitNamedZero(t, newNow, 5*time.Second, 0, c.label)
		})
	}
	expectStatus(t, r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), problem(""), nil)), "passed", 200)
}

// 켜지 않은 rust 는 컨테이너도 띄우지 않는다. 깨지면 빨강: 언어의 검사를 실행 뒤로 미루면.
func TestRustContract_켜지_않은_rust는_컨테이너_없이_422(t *testing.T) {
	var got runResp
	expectNoContainer(t, func() {
		got = shared(t).runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), dir(t, "rust/lru/tests"), nil))
	})
	expectReason(t, got, "invalid_input", "bad_language", 422)
}

// README "설정". 깨지면 빨강: 켠 rust 의 이미지 값의 공백을 보지 않으면(대조: 켜지 않았으면 보지 않는다).
func TestRustContract_켠_rust의_이미지_설정에_공백이_들면_뜨지_않는다(t *testing.T) {
	for _, image := range []string{" ", "runner-rust:1 # 새 판"} {
		env := baseEnv(t.TempDir())
		env["RUNNER_LANGUAGES"] = rustLanguages
		env["RUNNER_IMAGE_RUST"] = image
		if err, out := startExpectExit(t, env, 5*time.Second); err == nil || !strings.Contains(out, "RUNNER_IMAGE_RUST") {
			t.Errorf("RUNNER_IMAGE_RUST=%q: err = %v, want 까닭(RUNNER_IMAGE_RUST)을 남기고 실패:\n%s", image, err, tail(out, 1000))
		}
	}
	startRunner(t, func(env map[string]string) { env["RUNNER_IMAGE_RUST"] = "runner-rust:1 # 새 판" })
}

// 한 러너가 Rust 를 돌린 뒤에도 Python 의 실행은 그대로다. 깨지면 빨강: 작업 볼륨의 noexec · 환경 변수 · 거절 규칙을 언어와 상관없이 쓰면.
func TestRustContract_Rust를_켜도_Python의_실행에_Rust의_설정이_섞이지_않는다(t *testing.T) {
	t.Parallel()
	r := rustRunner(t)
	expectStatus(t, r.runLang(t, rustRequest("baseline", dir(t, "rust/lru/solution"), rustProblem(t, "", f("tests/one.rs", "#[test]\nfn one() {}\n")), nil)), "passed", 200)
	check := "import os\n\n\ndef test_environment():\n    assert os.environ['HOME'] == '/work/tmp'\n    assert [name for name in os.environ if 'CARGO' in name or 'RUST' in name] == []\n" +
		"    assert 'rust' not in os.environ.get('PATH', '')\n\n\ndef test_workspace_is_noexec():\n" +
		"    line = next(line for line in open('/proc/self/mounts') if line.split()[1] == '/work')\n    assert 'noexec' in line.split()[3].split(','), line\n"
	files := []file{f("answer.py", "VALUE = 1\n"), f("build.rs", "x"), f("Cargo.toml", "x"), f("rust-toolchain", "x"), f("tests/extra.rs", "x")}
	got := r.runLang(t, langReq{Language: pythonLang, Mode: "baseline", Files: files, Tests: []file{f("test_settings.py", check)}})
	expectStatus(t, got, "passed", 200)
	if len(got.Tests) != 2 {
		t.Fatalf("탐침 %v, want 둘", got.names())
	}
}
