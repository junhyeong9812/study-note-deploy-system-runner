package blackbox_test

import (
	"testing"
	"time"
)

// 설계 I5 · I6 · 명세 12-23 덧붙임 "격리": Go 의 실행에서 작업 자리의 noexec 만 빠지고 나머지 격리는 그대로이며, 작업 자리에 쓴 실행 파일이 할 수 있는
// 것도 그 안이다. 탐침은 Go 테스트(testdata/go/iso/*)로 쓴다 — 격리가 지켜질 때만 전부 통과한다.

// 명세 §5 ① · §14 "네트워크 없음".
// 깨지면 빨강: 컨테이너에 네트워크를 주면(NetworkMode none 을 빼면) 인터페이스 · 바깥 접속 탐침.
func TestGoIsolation_네트워크로_나갈_수_없다(t *testing.T) {
	r := goRunner(t)
	got := goProbe(t, r, "go/iso/network")
	if len(got.Tests) != 3 {
		t.Fatalf("탐침 %d개, want 3: %v", len(got.Tests), got.names())
	}
	waitNoOwnContainers(t, 5*time.Second)
}

// 명세 §2 · §15 "파일의 자리와 소유" · C15(테스트 단계에서 테스트 파일을 고치거나 지울 수 없다) · I2(Go 의 작업 자리는 nosuid · nodev · noexec 없음).
// 깨지면 빨강: 읽기 전용 루트를 빼면 쓰기 탐침 · 작업 볼륨 옵션에서 nosuid · nodev 를 빼거나 Go 에 noexec 를 붙이면 마운트 탐침(noexec 면 테스트 바이너리가
// 돌지 않아 결과가 없다) · 제출물의 소유를 바꾸면 테스트 파일 탐침.
func TestGoIsolation_쓸_수_있는_곳은_work_tmp뿐이고_작업_자리는_noexec가_아니다(t *testing.T) {
	r := goRunner(t)
	got := goProbe(t, r, "go/iso/writes")
	for _, name := range []string{
		"lru::TestCannotCreateFilesOutsideWorkTmp", "lru::TestCannotChangeOrRemoveTestFiles",
		"lru::TestWorkTmpIsWritableAndIsHomeAndTemporaryDirectory", "lru::TestWorkMountIsNosuidNodevWithoutNoexec",
		"lru::TestCannotWriteThroughCacheLinks",
	} {
		if got.outcome(name) != "passed" {
			t.Fatalf("%s 가 결과에 없거나 통과하지 않았다: %v", name, got.names())
		}
	}
}

// 명세 §2 · §14 "실행"(uid 10001 · 권한 전부 제거 · no-new-privileges · 프로세스 128 · 메모리 512MiB(swap 0) · CPU 1.0 · 호스트의 환경 변수를 넘기지 않는다)
// · I7(Go 의 환경 변수는 언어 설정이 정한다 — GOFLAGS 빔 · GOPROXY=off · GOTOOLCHAIN=local · CGO_ENABLED=0 · GOWORK=off · GOENV=off) · /work 에는 src · tmp 만.
// 깨지면 빨강: CapDrop 을 빼면 능력 탐침 · 언어 설정에서 GOFLAGS= 를 빼면 환경 탐침 · 상한 하나를 바꾸면 그 탐침.
func TestGoIsolation_uid_권한_환경_변수_자원_상한이_계약대로다(t *testing.T) {
	r := goRunner(t)
	got := goProbe(t, r, "go/iso/identity")
	if len(got.Tests) != 12 {
		t.Fatalf("탐침 %d개, want 12: %v", len(got.Tests), got.names())
	}
}

// I6 · C16: 작업 자리에 쓴 실행 파일(셸 스크립트 · 테스트 바이너리의 사본)이 할 수 있는 것도 격리 안이다 — 밖으로 나가지 못함 · /work/tmp 밖에 쓰지
// 못함 · 프로세스 128 · 디스크 64MiB. 탐침은 먼저 "실행이 됐다"(종료 0 · 표지 글)를 본다(그린 위장 막기).
// 깨지면 빨강: 네트워크 · 읽기 전용 루트 · pids 상한 · 작업 자리의 크기 상한 가운데 하나를 빼면 그 탐침 · Go 에 noexec 를 붙이면 "실행이 됐다"의
// 전제(결과가 없어 이 시험 전체). nosuid 를 빼면 위 TestGoIsolation_쓸_수_있는_곳은…(writes 의 마운트 탐침) · no-new-privileges 를 빼면
// TestGoIsolation_uid_권한…(identity 의 TestNoNewPrivilegesAndSeccomp)이 빨강이다 — setuid 사본은 주인이 uid 10001 이라 그 둘을 보지 못해 두지 않는다.
func TestGoIsolation_작업_자리의_실행_파일이_할_수_있는_것도_격리_안이다(t *testing.T) {
	r := goRunner(t)
	got := goProbe(t, r, "go/iso/executables")
	for _, name := range []string{
		"lru::TestShellScriptRunsFromWorkTmp", "lru::TestExecutableCannotReachOutside", "lru::TestExecutableCannotWriteElsewhere",
		"lru::TestExecutableCannotForkBeyondProcessLimit", "lru::TestExecutableCannotFillDiskBeyondWorkspace",
	} {
		if got.outcome(name) != "passed" {
			t.Fatalf("%s 가 결과에 없거나 통과하지 않았다: %v", name, got.names())
		}
	}
	waitNoOwnContainers(t, 5*time.Second)
	goHealthyAfter(t, r)
}

// 명세 §5 ③ · §14 "프로세스 128".
// 깨지면 빨강: PidsLimit 을 빼면 300개를 만든다.
func TestGoIsolation_프로세스를_끝없이_만들_수_없다(t *testing.T) {
	r := goRunner(t)
	goProbe(t, r, "go/iso/processes")
	waitNoOwnContainers(t, 5*time.Second)
	goHealthyAfter(t, r)
}

// 명세 §5 ④ · §13 "메모리 초과": 테스트가 메모리를 끝없이 쥐면 컨테이너의 상한(512MiB)에 걸려 memory_exceeded.
// 깨지면 빨강: 메모리 상한을 빼면 끝나지 않아 timeout(또는 호스트의 메모리).
func TestGoIsolation_메모리를_다_쓰면_memory_exceeded(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, langReq{Language: goLang, Mode: "baseline", Files: dir(t, "go/lru/solution"), Tests: merge(dir(t, "go/lru/tests"), dir(t, "go/memory")...), Limit: 60})
	expectStatus(t, got, "memory_exceeded", 200)
	waitNoOwnContainers(t, 5*time.Second)
	goHealthyAfter(t, r)
}
