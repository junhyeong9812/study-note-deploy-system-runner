package blackbox_test

import (
	"testing"
	"time"
)

// 명세 §2 "한 번에 도는 실행은 정해진 수(기본 1)까지 — 넘으면 기다리게 하지 않고 바쁨" · §14 "busy(동시에 하나 — 기다리게 하지 않고 429)".
func TestBusy_도는_중의_둘째_요청은_기다리지_않고_429_busy(t *testing.T) {
	r := shared(t)
	first := make(chan runResp, 1)
	go func() {
		first <- r.run(t, runReq{Mode: "baseline", Files: []file{f("answer.py", "SECONDS = 6\n")}, Tests: dir(t, "judge/sleep/tests"), Limit: 30})
	}()
	waitFor(t, 20*time.Second, "첫 실행이 돌고 그 컨테이너가 있다", func() bool {
		return num(r.health(t)["running"]) == 1 && len(ownContainers()) > 0
	})
	time.Sleep(500 * time.Millisecond)

	var second runResp
	var took time.Duration
	expectNoContainer(t, func() {
		start := time.Now()
		second = r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
		took = time.Since(start)
	})
	expectStatus(t, second, "busy", 429)
	if took > 2*time.Second {
		t.Fatalf("둘째 요청이 %v 기다렸다 — 기다리게 하지 않는다", took)
	}
	got := <-first
	expectStatus(t, got, "passed", 200)
	healthyAfter(t, r)
}

// 명세 §15 "하루 실행 수: RUNNER_DAILY_LIMIT … 넘으면 limit_reached(429)" — 하루의 수는 RUNNER_STATE_DIR 에 남아 다시 떠도 이어진다.
func TestDailyLimit_하루_상한을_넘으면_429_limit_reached이고_다시_떠도_이어진다(t *testing.T) {
	state := t.TempDir()
	set := func(env map[string]string) {
		env["RUNNER_DAILY_LIMIT"] = "1"
		env["RUNNER_STATE_DIR"] = state
	}
	r := startRunner(t, set)
	ok := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, ok, "passed", 200)
	var over runResp
	expectNoContainer(t, func() {
		over = r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	})
	expectStatus(t, over, "limit_reached", 429)
	r.stop()

	again := startRunner(t, set)
	var after runResp
	expectNoContainer(t, func() {
		after = again.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	})
	expectStatus(t, after, "limit_reached", 429)
}

// 명세 §14 "러너는 실행 때 이미지를 받지 않는다(없으면 runner_error)" · "runner_error(이미지 없음 · 엔진 오류 — 503)" ·
// /health 의 "이미지가 있는가".
func TestRunnerError_이미지가_없으면_503_runner_error이고_받아오지_않는다(t *testing.T) {
	missing := "runner-python:missing-" + randHex(4)
	r := startRunner(t, func(env map[string]string) { env["RUNNER_IMAGE_PYTHON"] = missing })
	// /health 의 코드는 health_degraded_test.go 가 본다(§16: 이미지가 없으면 503) — 여기서는 image_present 만.
	if _, m, _ := r.get(t, "/health", nil); m["image_present"] != false {
		v := m["image_present"]
		t.Fatalf("/health image_present = %v, want false", v)
	}
	var got runResp
	expectNoContainer(t, func() {
		got = r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	})
	expectStatus(t, got, "runner_error", 503)
	if _, err := dockerOut("image", "inspect", missing); err == nil {
		_, _ = dockerOut("rmi", missing)
		t.Fatalf("러너가 이미지 %s 를 받아 왔다", missing)
	}
}

// 명세 §14 "컨테이너 런타임의 이름을 설정 값(RUNNER_CONTAINER_RUNTIME — 비면 Docker 의 기본)" · 엔진 오류는 503 runner_error ·
// 오류 뒤에도 컨테이너가 남지 않는다.
func TestRunnerError_설정한_런타임을_쓰고_엔진이_거절하면_503_runner_error(t *testing.T) {
	rt := "runner-no-such-runtime"
	r := startRunner(t, func(env map[string]string) { env["RUNNER_CONTAINER_RUNTIME"] = rt })
	if v := r.health(t)["runtime"]; v != rt {
		t.Fatalf("/health runtime = %v, want %q", v, rt)
	}
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, got, "runner_error", 503)
	waitNoOwnContainers(t, 5*time.Second)
	if !r.alive() {
		t.Fatal("러너가 죽었다")
	}
}
