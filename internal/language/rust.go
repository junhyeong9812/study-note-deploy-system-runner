package language

import (
	"slices"
	"strings"

	"runner/internal/verdict"
)

// rustBuildFailedMarker 는 이미지의 고정 명령(images/rust/runner-rust-test)이 빌드 단계(cargo test --no-run)가 0 이 아닌 코드로 끝났을 때 남기는
// 표식 — 그 스크립트의 marker 와 같은 자리다(다른 언어와 같은 자리). 표식이 있고 결과 파일이 없을 때에만 build_failed(명세 §27).
const rustBuildFailedMarker = ScratchDirectory + "/build-failed"

// rustResultPath 는 테스트마다의 이름 · 종료 코드 · 시간 · 출력의 끝을 한 줄씩 적는 자리 — images/rust 의 두 스크립트의 result 와 짝이다.
const rustResultPath = ScratchDirectory + "/result.jsonl"

// rust 는 Rust(cargo test --no-run 으로 빌드 뒤 테스트마다 프로세스 하나)의 설정(명세 §26 · 설계 p7-5c 2.3).
// 환경 변수는 이미지의 ENV 와 합쳐지므로(컨테이너의 것이 이긴다) cargo 의 동작을 바꾸는 값은 이미지에 기대지 않고 여기에 전부 적는다.
// 격리는 다른 언어와 같고 작업 자리의 noexec 만 없다 — cargo 가 테스트 바이너리를 작업 자리(CARGO_TARGET_DIR)에 만들어 실행한다.
var rust = Settings{
	Name:          Rust,
	ImageVariable: "RUNNER_IMAGE_RUST",
	Command:       []string{"runner-rust-test"},
	Environment: []string{
		"PATH=/opt/rust/bin:/usr/local/bin:/usr/bin:/bin", // 도구를 직접 부른다 — rustup 의 대리 명령을 거치면 rust-toolchain.toml 이 힘을 갖는다
		"LANG=C.UTF-8",
		"HOME=" + ScratchDirectory,
		"TMPDIR=" + ScratchDirectory,
		"CARGO_HOME=/opt/cargo-home", // 이미지의 읽기 전용 설정 — 테스트 바이너리를 runner-rust-each 로 돌리게 한다
		"CARGO_TARGET_DIR=" + ScratchDirectory + "/target",
		"CARGO_INCREMENTAL=0", "CARGO_NET_OFFLINE=true", "CARGO_TERM_COLOR=never",
		"CARGO_PROFILE_DEV_DEBUG=0",     // 켜면 테스트 파일마다 약 7MiB — 8개에서 작업 자리 64MiB 에 닿는다(실측). 꺼도 패닉의 파일:줄:칸은 나온다
		"CARGO_PROFILE_DEV_OPT_LEVEL=1", // 0 이면 바른 O(1) 답이 속도 시험의 상한에 걸린다(실측)
	},
	ResultPath:        rustResultPath,
	ReadResult:        verdict.ParseRustTests,
	BuildFailedMarker: rustBuildFailedMarker,
	// 테스트 하나라도 실패하면 cargo 가 101 로 끝난다 — 결과에 없는 실패(목록을 읽지 못한 바이너리 · 부모를 죽임)를 잡는 그물로 켠다.
	ExitCodeLowers:           true,
	RunsWorkspaceExecutables: true,
	Notice: "통과는 결과 파일의 테스트 이름이 기대 목록과 정확히 같고, 테스트마다 종료 코드 0 과 테스트 도구의 완료 줄이 있으며, 테스트 도구가 실패 없이 끝났을 때만이다. " +
		"러너는 정직한 풀이와 실수(스택 넘침 · abort · exit(0) 포함)를 가르고, 도구가 저절로 줍는 파일(tests/ · build.rs · rust-toolchain · 문제의 것이 아닌 Cargo.toml · Cargo.lock)과 실행 중에 테스트 파일을 고치는 길을 막는다. " +
		"테스트와 풀이가 한 프로세스에서 도는 한, 완료 줄을 표준 출력에 직접 지어 찍고 exit(0) 하거나 결과 파일 · 뒤 테스트의 바이너리를 고치는 코드는 막지 못한다.",
	RejectedPaths: rustRejectedPaths,
}

// rustRejectedPaths 는 files 가운데 Rust 의 규칙에 걸리는 경로(설계 p7-5c 2.4 — 검사기 check_notes.py 의 rejected_by_rust_runner 와 같은 규칙).
// 마지막 조각이 Cargo.toml · Cargo.lock 이면 tests 에 같은 경로가 없을 때만 거절한다(같은 경로면 문제의 것으로 덮어쓴다).
func rustRejectedPaths(files, tests []string) []string {
	var rejected []string
	for _, path := range files {
		lastSegment := lastSegmentOf(path)
		isCargoFile := lastSegment == "Cargo.toml" || lastSegment == "Cargo.lock"
		if isRejectedByRust(path) || (isCargoFile && !slices.Contains(tests, path)) {
			rejected = append(rejected, path)
		}
	}
	return rejected
}

// isRejectedByRust: 테스트 파일과 같은 경로여도 거절하는 것(대소문자 그대로).
//   - 첫 조각이 tests — cargo 가 통합 테스트로 줍는다.
//   - 실행 폴더 루트의 build.rs — 빌드 단계에서 제출 코드가 돈다. 루트만 본다: src/build.rs 는 build 라는 평범한 모듈이고,
//     다른 자리를 빌드 스크립트로 가리키는 설정은 문제의 Cargo.toml 에만 있다.
//   - 마지막 조각이 rust-toolchain · rust-toolchain.toml — PATH 가 이미 힘을 없애지만 이중으로 막는다.
func isRejectedByRust(path string) bool {
	firstSegment, _, _ := strings.Cut(path, "/")
	lastSegment := lastSegmentOf(path)
	return firstSegment == "tests" || path == "build.rs" ||
		lastSegment == "rust-toolchain" || lastSegment == "rust-toolchain.toml"
}
