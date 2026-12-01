package blackbox_test

import (
	"strings"
	"testing"
	"time"
)

// 탐침(probe): 컨테이너 안에서 격리를 단언하는 테스트 — 격리가 지켜질 때만 전부 통과한다.
// 탐침의 결과는 baseline 으로 받는다: passed 가 아니면 실패한 탐침의 메시지를 보인다.
func probe(t *testing.T, r *runner, tests string) runResp {
	t.Helper()
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, tests), Limit: 60})
	if got.Status != "passed" {
		var failed []string
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				failed = append(failed, x.Name+": "+tail(x.Message, 600))
			}
		}
		t.Fatalf("격리 탐침이 통과하지 않았다(status=%q reason=%q):\n%s\n%s", got.Status, got.Reason, strings.Join(failed, "\n"), tail(got.Output, 1500))
	}
	return got
}

// 명세 §5 "제출 코드가 네트워크에 나가려 함" · §14 "네트워크 없음".
func TestIsolation_네트워크로_나갈_수_없다(t *testing.T) {
	r := shared(t)
	probe(t, r, "iso/network/tests")
	healthyAfter(t, r)
	waitNoOwnContainers(t, 5*time.Second)
}

// 명세 §5 "파일시스템 밖을 …" · §14 "읽기 전용 루트" · §15 "/work/src 는 root 소유 · 0444/0555 — 고치거나 지우거나 더하지 못한다 ·
// /work/tmp 는 uid 10001 이 쓰는 곳(TMPDIR · HOME) · /dev/shm 은 가장 작게 · 그 밖에 쓸 수 있는 마운트를 실측".
func TestIsolation_쓸_수_있는_곳은_work_tmp뿐이다(t *testing.T) {
	r := shared(t)
	probe(t, r, "iso/writes/tests")
	healthyAfter(t, r)
}

// 명세 §2 "비밀값 없음 · root 아님 · 권한 추가 없음 · 상한" · §14 "uid 10001 · 권한 전부 제거 · no-new-privileges · 프로세스 128 ·
// 메모리 512MB(swap 같게) · CPU 1.0 · 환경 변수는 정해진 것만(호스트의 것을 넘기지 않는다)" · §15 "PYTHONDONTWRITEBYTECODE=1".
func TestIsolation_uid_권한_환경_변수_자원_상한이_계약대로다(t *testing.T) {
	r := shared(t)
	probe(t, r, "iso/identity/tests")
}

// 명세 §5 "프로세스를 끝없이 만듦" — 상한(128) 아래에서만 만든다 · 끝없이 만드는 코드는 시간 상한에서 끝난다.
func TestIsolation_프로세스를_끝없이_만들_수_없다(t *testing.T) {
	r := shared(t)
	probe(t, r, "iso/processes/tests")

	start := time.Now()
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "iso/forkbomb/tests"), Limit: 2})
	expectStatus(t, got, "timeout", 200)
	if d := time.Since(start); d > 2*time.Second+10*time.Second+8*time.Second {
		t.Fatalf("시간 상한(2초 + 준비 여유 10초)을 한참 넘겨 %v 걸렸다", d)
	}
	waitNoOwnContainers(t, 5*time.Second)
	healthyAfter(t, r)
}

// 명세 §5 "메모리를 다 씀" · §13 "메모리 초과(137)는 결과 없음이 아니라 메모리 초과로 보인다" · §15 끝의 우선순위.
func TestIsolation_메모리를_다_쓰면_memory_exceeded(t *testing.T) {
	r := shared(t)
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "iso/memory/tests"), Limit: 60})
	expectStatus(t, got, "memory_exceeded", 200)
	waitNoOwnContainers(t, 5*time.Second)
	healthyAfter(t, r)
}

// 명세 §5 "끝나지 않음" · §14 "벽시계 상한 = time_limit_seconds + 준비 여유(10초) — 넘으면 kill" ·
// §15 "시간 초과로 죽인 실행은 종료 코드가 137 이어도 timeout".
func TestIsolation_끝나지_않으면_시간_상한에서_죽이고_timeout(t *testing.T) {
	r := shared(t)
	start := time.Now()
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "iso/spin/tests"), Limit: 2})
	d := time.Since(start)
	expectStatus(t, got, "timeout", 200)
	if d < 2*time.Second {
		t.Fatalf("시간 상한(2초)보다 먼저(%v) 끝났다", d)
	}
	if d > 2*time.Second+10*time.Second+8*time.Second {
		t.Fatalf("시간 상한(2초 + 준비 여유 10초)을 한참 넘겨 %v 걸렸다", d)
	}
	waitNoOwnContainers(t, 5*time.Second)
	healthyAfter(t, r)
}

// 명세 §5 "테스트 파일을 덮어쓰려 함" · §15 "실행 중에 테스트 파일을 고치는 길을 막는다".
// 풀이가 import 되며 아직 모이지 않은 테스트 파일을 고치기 · 바꿔치기 · 지우기 · 새 테스트 더하기를 시도한다 — 판정이 바뀌지 않는다.
func TestIsolation_실행_중에_테스트_파일을_고치거나_지울_수_없다(t *testing.T) {
	r := shared(t)
	got := r.run(t, runReq{Mode: "judge", Files: dir(t, "iso/tamper/files"), Tests: dir(t, "iso/tamper/tests"),
		Expected: []string{"test_a_import::test_import", "test_tamper_victim::test_victim"}})
	expectStatus(t, got, "failed", 200)
	if o := got.outcome("test_tamper_victim::test_victim"); o != "failed" {
		t.Fatalf("test_victim = %q, want failed(문제의 테스트가 그대로 돌아야 한다)\n%s", o, got)
	}
	healthyAfter(t, r)
}

// 명세 §5 "출력을 끝없이 냄" · §14 "표준 출력의 끝부분(64KB 까지 · 잘렸는지)" · §15 "출력의 상한".
func TestIsolation_출력이_많으면_끝부분_64KB만_싣고_잘림을_표시한다(t *testing.T) {
	r := shared(t)
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "iso/flood/tests"), Limit: 60})
	expectStatus(t, got, "failed", 200)
	if len(got.Output) > 64<<10 {
		t.Fatalf("output = %d바이트, want 64KB 이하", len(got.Output))
	}
	if !got.OutputTruncated {
		t.Fatalf("output_truncated = false, want true (3MB 를 냈다)")
	}
	if !strings.Contains(got.Output, "1 failed") {
		t.Fatalf("output 이 끝부분(pytest 의 요약)이 아니다: …%q", tail(got.Output, 200))
	}
	healthyAfter(t, r)
}

// 명세 §5 "출력을 끝없이 냄 — 러너와 서버가 멀쩡" — 잡히지 않은 진짜 출력으로 끝없이 쓴다.
func TestIsolation_출력을_끝없이_내도_러너가_멀쩡하다(t *testing.T) {
	r := startRunner(t, nil)
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "iso/flood-endless/tests"), Limit: 3})
	expectStatus(t, got, "timeout", 200)
	if len(got.Output) > 64<<10 || !got.OutputTruncated {
		t.Fatalf("output = %d바이트 · truncated=%v, want 64KB 이하 · true", len(got.Output), got.OutputTruncated)
	}
	if kb := r.vmHWM(); kb > 200*1024 {
		t.Fatalf("러너의 최대 상주 메모리가 %dKB — 출력을 메모리에 쌓고 있다", kb)
	}
	waitNoOwnContainers(t, 5*time.Second)
	healthyAfter(t, r)
}
