package blackbox_test

import (
	"strings"
	"testing"
	"time"
)

// 계약 9: Node 의 실행에서도 격리는 지금(Python)과 같다 — isolation_test.go 의 탐침을 Node(node:test)로 옮긴 것.
// 이번 범위에서는 모든 언어가 지금의 격리 그대로다(명세 §26 의 noexec 칸은 Go · Rust 묶음) — 작업 자리(/work/tmp)에서 실행할 수 없음도 본다.

// nodeProbe 는 탐침 테스트를 JS 의 모범 답안 위에 baseline 으로 돌린다 — passed 가 아니면 실패한 탐침의 메시지를 보인다.
func nodeProbe(t *testing.T, r *runner, tests string) runResp {
	t.Helper()
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, tests), Limit: 60})
	if got.Status != "passed" {
		var failed []string
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				failed = append(failed, x.Name+": "+tail(x.Message, 600))
			}
		}
		t.Fatalf("격리 탐침이 통과하지 않았다(status=%q reason=%q):\n%s\n%s", got.Status, got.Reason, strings.Join(failed, "\n"), tail(got.Output, 1500))
	}
	if len(got.Tests) == 0 {
		t.Fatalf("탐침의 테스트가 하나도 읽히지 않았다: %s", got)
	}
	return got
}

// 명세 §5 ① · §14 "네트워크 없음".
func TestNodeIsolation_네트워크로_나갈_수_없다(t *testing.T) {
	r := nodeRunner(t)
	nodeProbe(t, r, "node/iso/network/tests")
	waitNoOwnContainers(t, 5*time.Second)
}

// 명세 §5 ② · §15 "파일의 자리와 소유"(/work/src 는 root · 0444/0555 · /work/tmp 만 쓴다 · /dev/shm 은 가장 작게 · 쓸 수 있는 마운트의 실측)
// + README "작업 볼륨 nosuid,nodev,noexec"(작업 자리에 쓴 파일을 실행할 수 없다).
func TestNodeIsolation_쓸_수_있는_곳은_work_tmp뿐이고_그곳에서_실행할_수_없다(t *testing.T) {
	r := nodeRunner(t)
	got := nodeProbe(t, r, "node/iso/writes/tests")
	if got.outcome("writes.test.mjs::work tmp is noexec") != "passed" {
		t.Fatalf("noexec 탐침이 결과에 없거나 통과하지 않았다: %v", got.names())
	}
}

// 명세 §2 · §14 "실행"(uid 10001 · 권한 전부 제거 · no-new-privileges · 프로세스 128 · 메모리 512MB(swap 0) · CPU 1.0 · 호스트의 환경 변수를 넘기지 않는다).
func TestNodeIsolation_uid_권한_환경_변수_자원_상한이_계약대로다(t *testing.T) {
	r := nodeRunner(t)
	nodeProbe(t, r, "node/iso/identity/tests")
}

// 명세 §5 ③ · §14 "프로세스 128".
func TestNodeIsolation_프로세스를_끝없이_만들_수_없다(t *testing.T) {
	r := nodeRunner(t)
	nodeProbe(t, r, "node/iso/processes/tests")
	waitNoOwnContainers(t, 5*time.Second)
	nodeHealthyAfter(t, r)
}

// 명세 §5 ⑤ · §14 "벽시계 상한 = time_limit_seconds + 준비 여유(10초)" · §15 "시간 초과로 죽인 실행은 137 이어도 timeout".
func TestNodeIsolation_끝나지_않으면_시간_상한에서_죽이고_timeout(t *testing.T) {
	r := nodeRunner(t)
	start := time.Now()
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/iso/spin/tests"), Limit: 2})
	d := time.Since(start)
	expectStatus(t, got, "timeout", 200)
	if d < 2*time.Second || d > 2*time.Second+10*time.Second+8*time.Second {
		t.Fatalf("걸린 시간 %v — 시간 상한(2초)보다 먼저 끝났거나 상한(2초 + 준비 여유 10초)을 한참 넘겼다", d)
	}
	waitNoOwnContainers(t, 5*time.Second)
	nodeHealthyAfter(t, r)
}
