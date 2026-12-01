package blackbox_test

import (
	"strings"
	"testing"
	"time"
)

// 명세 §16 "엔진이 탈 났을 때(고장을 끼워 넣는 가짜 엔진으로 테스트를 먼저 쓴다)". 가짜 엔진 = faultengine_test.go.
// 러너를 RUNNER_DOCKER_SOCKET=<가짜 엔진의 소켓> 으로 띄운다.

// faultRunner 는 가짜 엔진과 그것을 쓰는 러너를 띄운다. 테스트가 끝나면 러너를 내리고 남은 것을 직접 지운다.
func faultRunner(t *testing.T, fault string) (*faultEngine, *runner) {
	t.Helper()
	e := newFaultEngine(t, fault)
	removeLeftoversAfter(t, e)
	r := startRunner(t, func(env map[string]string) { env["RUNNER_DOCKER_SOCKET"] = e.sock })
	return e, r
}

func tinyPass() runReq {
	return runReq{Mode: "judge", Expected: []string{"test_one::test_ok"}}
}

// 가짜 엔진 자체의 검증: 고장 없이 넘기면 작은 통과 문제가 그대로 passed 이고 컨테이너 · 볼륨이 남지 않는다
// (exec 의 hijack 스트림도 그대로 흐른다 — 아래 고장 테스트들의 대조군).
func TestFaultEngine_고장_없이_넘기면_작은_통과_문제가_그대로_passed(t *testing.T) {
	e, r := faultRunner(t, faultNone)
	q := tinyPass()
	q.Files, q.Tests = dir(t, "tiny/solution"), dir(t, "tiny/tests")
	got := r.run(t, q)
	expectStatus(t, got, "passed", 200)
	if !strings.Contains(got.Output, "passed") {
		t.Fatalf("exec 의 출력이 흐르지 않았다(output 에 pytest 의 요약이 없다)\n%s\n%s", got, e)
	}
	waitNoOwnContainers(t, 5*time.Second)
	for _, v := range e.createdVolumes() {
		if volumeExists(v) {
			t.Fatalf("볼륨 %s 가 남았다\n%s", v, e)
		}
	}
	if code, m, _ := r.get(t, "/health", nil); code != 200 || m["status"] != "ok" {
		t.Fatalf("가짜 엔진을 거친 /health = %d %v, want 200 ok", code, m)
	}
}

// 볼륨 만들기를 엔진에 넘긴 뒤 응답을 주지 않고 연결을 닫는다 → 요청은 runner_error, 그리고 몇 초 안에 그 볼륨이 없다
// (명세 §16 "볼륨 만들기의 응답을 잃어도 정해 둔 이름의 볼륨을 지운다").
func TestEngineFault_볼륨_만들기의_응답을_잃어도_runner_error이고_그_볼륨을_지운다(t *testing.T) {
	e, r := faultRunner(t, faultVolumeDrop)
	q := tinyPass()
	q.Files, q.Tests = dir(t, "tiny/solution"), dir(t, "tiny/tests")
	got := r.run(t, q)
	if e.hit(faultVolumeDrop) == 0 {
		t.Fatalf("전제가 틀렸다 — 러너가 볼륨을 만들지 않아 고장이 끼워지지 않았다\n%s", e)
	}
	expectStatus(t, got, "runner_error", 503)
	vols := e.createdVolumes()
	waitFor(t, 10*time.Second, "응답을 잃은 볼륨이 지워진다 "+strings.Join(vols, ","), func() bool {
		for _, v := range vols {
			if volumeExists(v) {
				return false
			}
		}
		return true
	})
	waitNoOwnContainers(t, 5*time.Second)
}

// 테스트는 금방 끝나는데 결과 꺼내기를 기한(time_limit_seconds + 준비 여유)이 지날 때까지 붙잡는다 → timeout(runner_error 가 아니다)
// (명세 §16 "테스트가 끝난 뒤 결과를 꺼내다 기한이 지나면 runner_error 가 아니라 timeout").
func TestEngineFault_결과를_꺼내다_기한이_지나면_runner_error가_아니라_timeout(t *testing.T) {
	e, r := faultRunner(t, faultArchiveHold)
	q := tinyPass()
	q.Files, q.Tests, q.Limit = dir(t, "tiny/solution"), dir(t, "tiny/tests"), 1
	got := r.run(t, q)
	if e.hit(faultArchiveHold) == 0 {
		t.Fatalf("전제가 틀렸다 — 결과 꺼내기(GET archive)가 오지 않아 고장이 끼워지지 않았다\n%s\n%s", got, e)
	}
	expectStatus(t, got, "timeout", 200)
	waitNoOwnContainers(t, 10*time.Second)
}

// exec 의 출력 스트림을 틀(8바이트 머리 + 몸)의 몸 중간에서 끊는다 → runner_error(조용히 passed · failed 가 아니다)
// (명세 §16 "출력 스트림이 틀 중간에서 끊기면 runner_error").
func TestEngineFault_출력_스트림이_틀_중간에서_끊기면_runner_error(t *testing.T) {
	e, r := faultRunner(t, faultExecCut)
	q := tinyPass()
	q.Files, q.Tests = dir(t, "tiny/solution"), dir(t, "tiny/tests")
	got := r.run(t, q)
	if e.hit("exec-cut-frame") == 0 {
		t.Fatalf("전제가 틀렸다 — exec 의 출력에 끊을 틀이 없었다\n%s\n%s", got, e)
	}
	expectStatus(t, got, "runner_error", 503)
	waitNoOwnContainers(t, 10*time.Second)
}

// 컨테이너 지우기를 늘 500 으로 답한다 → 요청의 응답은 판정대로(passed) 오되, /health 의 leaked_containers 가 1 이상 ·
// 러너의 출력에 ERROR 줄(명세 §15 "그래도 실패하면 ERROR 로그 한 줄과 헬스의 leaked_containers" · §16).
// 끝에서 고장을 풀고 그 컨테이너 · 볼륨을 직접 지운다(removeLeftoversAfter).
func TestEngineFault_지우기가_계속_실패하면_leaked_containers가_늘고_ERROR_줄이_나온다(t *testing.T) {
	e, r := faultRunner(t, faultDelete500)
	q := tinyPass()
	q.Files, q.Tests = dir(t, "tiny/solution"), dir(t, "tiny/tests")
	got := r.run(t, q)
	if e.hit(faultDelete500) == 0 {
		t.Fatalf("전제가 틀렸다 — 컨테이너 지우기가 오지 않았다\n%s\n%s", got, e)
	}
	expectStatus(t, got, "passed", 200)
	var m map[string]any
	waitFor(t, 10*time.Second, "/health 의 leaked_containers 가 1 이상", func() bool {
		_, m, _ = r.get(t, "/health", nil)
		v, ok := m["leaked_containers"].(float64)
		return ok && v >= 1
	})
	hasError := false
	for _, l := range strings.Split(r.out.String(), "\n") {
		if strings.Contains(l, "ERROR") {
			hasError = true
		}
	}
	if !hasError {
		t.Fatalf("러너의 출력에 ERROR 줄이 없다:\n%s", tail(r.out.String(), 3000))
	}
}
