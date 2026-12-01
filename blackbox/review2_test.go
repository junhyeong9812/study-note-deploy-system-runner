package blackbox_test

// 명세 §17(P1-3 리뷰 2차의 반영 — 앞 절보다 우선)의 "지금 고친다" 다섯 줄을 지키는 테스트.
// 가짜 엔진 = faultengine_test.go(§17 로 고장 셋을 더함: image-hold · info-hold · delete-slow).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 러너가 만드는 것의 이름(TESTING.md "정한 것" — §17 "그 이름의 볼륨이 다시 생기지 않았는지는 테스트가 이름으로 센다").
const (
	runContainerPrefix = "runner-run-"
	workVolumePrefix   = "runner-work-"
)

// 준비 단계를 덮는 끊기의 지연 — 0.03~0.3초를 스무 가지로 고르게.
// 횟수의 근거(TESTING.md): 고치기 전의 러너에서 열 가지(0.03~0.3초 · 0.03초 간격)로 클라이언트 · SIGTERM 각각 네 번 돌려 끊기 하나가 남길 비율이
// 약 0.25(2~3/10 — 볼륨 만들기 ~ 컨테이너 만들기 사이에 끊긴 것)였다. 스무 번이면 한 번도 남기지 않을 확률이 0.75^20 ≈ 0.3%.
var prepCutDelays = func() []time.Duration {
	var ds []time.Duration
	for i := 0; i < 20; i++ {
		ds = append(ds, 30*time.Millisecond+time.Duration(i)*270*time.Millisecond/19)
	}
	return ds
}()

// namedNow 는 지금 엔진에 있는 이름이 runner-run- 인 컨테이너(멈춘 것 포함)와 runner-work- 인 볼륨(표지와 무관하게).
func namedNow(t *testing.T) (containers, volumes []string) {
	t.Helper()
	out, err := dockerOut("ps", "-a", "--format", "{{.Names}}")
	if err != nil {
		t.Fatalf("docker ps: %v %s", err, out)
	}
	for _, n := range strings.Fields(out) {
		if strings.HasPrefix(n, runContainerPrefix) {
			containers = append(containers, n)
		}
	}
	out, err = dockerOut("volume", "ls", "--format", "{{.Name}}")
	if err != nil {
		t.Fatalf("docker volume ls: %v %s", err, out)
	}
	for _, n := range strings.Fields(out) {
		if strings.HasPrefix(n, workVolumePrefix) {
			volumes = append(volumes, n)
		}
	}
	sort.Strings(containers)
	sort.Strings(volumes)
	return
}

func minus(a []string, before map[string]bool) []string {
	var out []string
	for _, x := range a {
		if !before[x] {
			out = append(out, x)
		}
	}
	return out
}

// namedBaseline 은 테스트를 시작할 때 있던 이름(다른 테스트 · 이 PC 의 것 — 세지 않고 지우지 않는다)을 기억하고,
// 테스트가 끝나면 그 뒤에 생긴 runner-run- 컨테이너와 runner-work- 볼륨을 직접 지운다(판정은 테스트가 먼저 한다).
// 돌려주는 함수는 지금 새로 생겨 있는 것을 센다.
func namedBaseline(t *testing.T) func() (containers, volumes []string) {
	t.Helper()
	c0, v0 := namedNow(t)
	before := map[string]bool{}
	for _, x := range append(c0, v0...) {
		before[x] = true
	}
	newNow := func() ([]string, []string) {
		c, v := namedNow(t)
		return minus(c, before), minus(v, before)
	}
	t.Cleanup(func() {
		c, v := newNow()
		for _, n := range c {
			t.Logf("뒷정리: 컨테이너 %s 를 직접 지운다", n)
			_, _ = dockerOut("rm", "-f", "-v", n)
		}
		for _, n := range v {
			t.Logf("뒷정리: 볼륨 %s 를 직접 지운다", n)
			_, _ = dockerOut("volume", "rm", "-f", n)
		}
	})
	return newNow
}

// waitNamedZero 는 새로 생긴 runner-run- 컨테이너 · runner-work- 볼륨이 within 안에 0 이 되고, 그 뒤 hold 동안 다시 생기지 않는지 본다.
func waitNamedZero(t *testing.T, newNow func() ([]string, []string), within, hold time.Duration, ctx string) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		c, v := newNow()
		if len(c)+len(v) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: %v 뒤에도 남았다 — 컨테이너 %d %v · 볼륨 %d %v", ctx, within, len(c), c, len(v), v)
		}
		time.Sleep(200 * time.Millisecond)
	}
	time.Sleep(hold)
	if c, v := newNow(); len(c)+len(v) != 0 {
		t.Fatalf("%s: 0 이 된 뒤 %v 안에 다시 생겼다 — 컨테이너 %v · 볼륨 %v", ctx, hold, c, v)
	}
}

// sleepRun 은 몇 초 자는 baseline 요청의 몸(끊기가 exec 뒤에 떨어져도 실행이 아직 돈다).
func sleepRun(t *testing.T, seconds int) []byte {
	t.Helper()
	b, _ := json.Marshal(runReq{Mode: "baseline", Files: []file{f("answer.py", fmt.Sprintf("SECONDS = %d\n", seconds))}, Tests: dir(t, "judge/sleep/tests"), Limit: 30}.body())
	return b
}

// 명세 §17 "준비 단계에서 끊기면 컨테이너 · 볼륨이 남는다" — 클라이언트가 끊는 쪽.
// 0.03~0.3초의 열 가지 지연으로 끊고, 끊을 때마다 running 이 0 이 되기를 기다린다. 다 끊은 뒤 이름이 runner-run- 인 컨테이너와
// runner-work- 인 볼륨이 **이름으로 세어**(표지와 무관하게) 10초 안에 0 이고, 그 뒤 3초 동안 다시 생기지 않는다.
// 고장 없는 가짜 엔진은 끊은 그때 러너가 엔진에 어디까지 불렀는지를 적는 데만 쓴다.
func TestCleanup_준비_단계에서_클라이언트가_끊어도_이름으로_센_컨테이너와_볼륨이_0이다(t *testing.T) {
	newNow := namedBaseline(t)
	e, r := faultRunner(t, faultNone)
	body := sleepRun(t, 3)
	var where []string
	leaks := 0
	for i, d := range prepCutDelays {
		c0, v0 := newNow()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		start := e.logLen()
		go func() {
			defer close(done)
			_, _ = r.postRaw(ctx, "/runs", body, map[string]string{"X-Runner-Secret": r.secret})
		}()
		time.Sleep(d)
		cancel()
		at := e.lastCall()
		<-done
		waitFor(t, 20*time.Second, "running 이 0 으로 돌아온다", func() bool { return num(r.health(t)["running"]) == 0 })
		time.Sleep(time.Second)
		c, v := newNow()
		dc, dv := len(c)-len(c0), len(v)-len(v0)
		if dc+dv > 0 {
			leaks++
		}
		where = append(where, fmt.Sprintf("#%d %v: 끊은 그때 엔진 호출 %d개 · 마지막 %q → running 0 · 1초 뒤 새로 남은 컨테이너 %d · 볼륨 %d",
			i+1, d, e.logLen()-start, at, dc, dv))
	}
	t.Logf("끊기마다(남긴 끊기 %d/%d):\n  %s", leaks, len(prepCutDelays), strings.Join(where, "\n  "))
	vols := e.createdVolumes()
	if len(vols) == 0 {
		t.Fatalf("전제가 틀렸다 — 열 번 모두 러너가 볼륨을 만들기 전에 끊겼다(지연을 다시 봐야 한다)\n%s", e)
	}
	for _, v := range vols {
		if !strings.HasPrefix(v, workVolumePrefix) {
			t.Fatalf("전제가 틀렸다 — 러너의 볼륨 이름 %q 가 %s 로 시작하지 않는다(이름으로 셀 수 없다)", v, workVolumePrefix)
		}
	}
	waitNamedZero(t, newNow, 10*time.Second, 3*time.Second, "클라이언트가 준비 단계에서 끊은 뒤")
	healthyAfter(t, r)
	waitNamedZero(t, newNow, 5*time.Second, 0, "대조(정상 실행) 뒤")
}

// 같은 것을 SIGTERM 으로: 지연마다 러너를 새로 띄워 요청을 보내고 그 지연 뒤 SIGTERM → 러너가 끝난 뒤(30초 안)
// 이름으로 센 runner-run- 컨테이너 · runner-work- 볼륨이 0 이고 3초 동안 다시 생기지 않는다.
func TestShutdown_준비_단계에서_SIGTERM을_받아도_이름으로_센_컨테이너와_볼륨이_0이다(t *testing.T) {
	newNow := namedBaseline(t)
	e := newFaultEngine(t, faultNone)
	body := sleepRun(t, 3)
	var where []string
	leaks := 0
	for i, d := range prepCutDelays {
		c0, v0 := newNow()
		r := startRunner(t, func(env map[string]string) { env["RUNNER_DOCKER_SOCKET"] = e.sock })
		start := e.logLen()
		type res struct {
			code int
			err  error
		}
		done := make(chan res, 1)
		go func() {
			got, err := r.postRaw(context.Background(), "/runs", body, map[string]string{"X-Runner-Secret": r.secret})
			done <- res{got.code, err}
		}()
		time.Sleep(d)
		if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		at := e.lastCall()
		select {
		case <-r.done:
		case <-time.After(30 * time.Second):
			t.Fatalf("#%d: SIGTERM 뒤 30초 안에 러너가 끝나지 않았다", i+1)
		}
		got := <-done
		time.Sleep(500 * time.Millisecond)
		c, v := newNow()
		dc, dv := len(c)-len(c0), len(v)-len(v0)
		if dc+dv > 0 {
			leaks++
		}
		where = append(where, fmt.Sprintf("#%d %v: SIGTERM 그때 엔진 호출 %d개 · 마지막 %q · 응답 %d %v → 끝나고 0.5초 뒤 새로 남은 컨테이너 %d · 볼륨 %d",
			i+1, d, e.logLen()-start, at, got.code, got.err, dc, dv))
	}
	t.Logf("SIGTERM 마다(남긴 것 %d/%d):\n  %s", leaks, len(prepCutDelays), strings.Join(where, "\n  "))
	if len(e.createdVolumes()) == 0 {
		t.Fatalf("전제가 틀렸다 — 열 번 모두 러너가 볼륨을 만들기 전에 내려갔다(지연을 다시 봐야 한다)\n%s", e)
	}
	// 러너는 모두 끝났다 — 남은 것은 영영 남는다. 엔진이 늦게 끝내는 만들기를 위해 3초를 더 본다.
	waitNamedZero(t, newNow, 3*time.Second, 3*time.Second, "준비 단계에서 SIGTERM 을 받은 러너들이 끝난 뒤")
}

// 명세 §17 "내려갈 때의 뒷정리": 내려갈 때는 도는 실행의 지우기가 끝나기를 기다린다.
// 컨테이너 지우기(DELETE /containers/…)를 한 번에 2초씩 늦추고(그 사이에 러너가 끊으면 엔진에 넘기지 않는다 — 러너가 기다리지 않고
// 끝나면 지우기가 일어나지 않는다), 실행 중에 SIGTERM → 503 runner_error · shutting_down · 러너가 끝난 뒤 그 실행의 컨테이너 · 볼륨 0 ·
// 종료 코드 0.
func TestShutdown_지우기가_늦어도_러너는_지우기를_기다려_컨테이너와_볼륨을_남기지_않고_0으로_끝난다(t *testing.T) {
	newNow := namedBaseline(t)
	e, r := faultRunner(t, faultDeleteSlow)
	body := sleepRun(t, 40)
	type result struct {
		resp runResp
		err  error
	}
	done := make(chan result, 1)
	go func() {
		resp, err := r.postRaw(context.Background(), "/runs", body, map[string]string{"X-Runner-Secret": r.secret})
		done <- result{resp, err}
	}()
	waitFor(t, 20*time.Second, "실행이 시작되고 컨테이너가 생긴다", func() bool {
		return num(r.health(t)["running"]) == 1 && len(ownContainers()) > 0
	})
	time.Sleep(time.Second)
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	var got result
	select {
	case got = <-done:
	case <-time.After(60 * time.Second):
		t.Fatal("SIGTERM 뒤 60초 안에 응답이 오지 않았다")
	}
	select {
	case <-r.done:
	case <-time.After(60 * time.Second):
		t.Fatal("SIGTERM 뒤 60초 안에 러너가 끝나지 않았다")
	}
	if e.hit(faultDeleteSlow) == 0 {
		t.Fatalf("전제가 틀렸다 — 러너가 컨테이너 지우기를 부르지 않았다(늦출 것이 없었다)\n%s\n출력:\n%s", e, tail(r.out.String(), 2000))
	}
	if got.err != nil {
		t.Errorf("SIGTERM 뒤 응답 없이 끊겼다: %v", got.err)
	} else if got.resp.code != 503 || got.resp.Status != "runner_error" || got.resp.Reason != "shutting_down" {
		t.Errorf("응답 = %s, want 503 runner_error · reason shutting_down", got.resp)
	}
	if c, v := newNow(); len(c)+len(v) != 0 {
		t.Errorf("러너가 끝났는데 컨테이너 %v · 볼륨 %v 가 남았다(지우기를 기다리지 않았다)\n%s\n출력:\n%s", c, v, e, tail(r.out.String(), 2000))
	}
	if left := ownContainers(); len(left) != 0 {
		t.Errorf("러너가 끝났는데 러너의 표지가 붙은 컨테이너가 남았다: %v", left)
	}
	if r.waitErr != nil {
		t.Errorf("러너의 종료 = %v, want 코드 0\n%s", r.waitErr, tail(r.out.String(), 2000))
	}
}

// heldRun 은 image-hold 를 켠 가짜 엔진과 러너를 띄우고(뜬 뒤에 켠다 — 뜰 때의 /health 가 부르는 이미지 조회는 넘긴다),
// 추적 ID 를 붙인 실행 요청을 보내 그 실행의 이미지 조회가 붙잡히기를 기다린다.
func heldRun(t *testing.T, ctx context.Context) (*faultEngine, *runner, string, chan error, chan runResp) {
	t.Helper()
	e, r := faultRunner(t, faultNone)
	e.setFault(faultImageHold)
	rid := "bb-held-" + randHex(6)
	body, _ := json.Marshal(runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body())
	errc, respc := make(chan error, 1), make(chan runResp, 1)
	go func() {
		resp, err := r.postRaw(ctx, "/runs", body, map[string]string{"X-Runner-Secret": r.secret, "X-Request-Id": rid})
		errc <- err
		respc <- resp
	}()
	deadline := time.Now().Add(10 * time.Second)
	for e.hit(faultImageHold) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("전제가 틀렸다 — 실행이 10초 안에 이미지를 묻지 않아 붙잡을 것이 없었다\n%s", e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	return e, r, rid, errc, respc
}

// 명세 §17 "끊긴 까닭은 실행 앞 단계에서도 가른다": 이미지를 묻는 사이에 내려가면 503 runner_error · reason shutting_down
// (engine_error 가 아니다).
func TestShutdown_이미지를_묻는_사이에_SIGTERM이면_503_runner_error_shutting_down(t *testing.T) {
	_, r, _, errc, respc := heldRun(t, context.Background())
	if err := r.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	var err error
	select {
	case err = <-errc:
	case <-time.After(30 * time.Second):
		t.Fatal("SIGTERM 뒤 30초 안에 응답이 오지 않았다")
	}
	got := <-respc
	if err != nil {
		t.Fatalf("SIGTERM 뒤 응답 없이 끊겼다: %v", err)
	}
	expectStatus(t, got, "runner_error", 503)
	if got.Reason != "shutting_down" {
		t.Fatalf("reason = %q, want shutting_down (engine_error 가 아니다)\n%s", got.Reason, got)
	}
}

// 같은 사이에 클라이언트가 끊으면 응답 없이 끝내고 cancelled 로 센다 — 그 요청의 ERROR 줄을 남기지 않는다.
func TestCleanup_이미지를_묻는_사이에_클라이언트가_끊으면_ERROR_줄_없이_cancelled로_센다(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	_, r, rid, errc, _ := heldRun(t, ctx)
	cancel()
	<-errc
	hdr := map[string]string{"X-Runner-Settings-Secret": r.settings}
	var raw []byte
	ok := false
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		code, m, _ := r.get(t, "/usage", hdr)
		raw, _ = json.Marshal(m)
		today, _ := m["today"].(map[string]any)
		by, _ := today["by_status"].(map[string]any)
		if code == 200 && num(by["cancelled"]) == 1 {
			ok = true
			break
		}
	}
	time.Sleep(500 * time.Millisecond)
	for _, l := range strings.Split(r.out.String(), "\n") {
		if strings.Contains(l, rid) && strings.Contains(l, "ERROR") {
			t.Errorf("클라이언트가 끊은 요청에 ERROR 줄이 남았다: %s", l)
		}
	}
	if !ok {
		t.Errorf("15초 안에 /usage 의 today.by_status.cancelled 가 1 이 되지 않았다: %s\n출력:\n%s", raw, tail(r.out.String(), 1500))
	}
}

// 명세 §17 "런타임 이름 묻기에 기한": RUNNER_CONTAINER_RUNTIME 이 비고 엔진의 /info 가 붙잡혀도 /health 는 7초 안에 답한다
// (붙잡힌 실행이 헬스와 다른 요청을 막지 않는다). 런타임 이름을 아직 모르는 러너여야 하므로 가짜 엔진은 뜨기 전부터 /info 를 모두 붙잡는다.
// 러너가 뜰 때 /info 를 묻지 않으면 실행 하나를 보내 묻게 한다. 러너가 /info 를 한 번도 묻지 않으면 전제가 틀린 것이라 실패한다.
func TestHealth_런타임_이름을_묻는_것이_붙잡혀도_7초_안에_답한다(t *testing.T) {
	e := newFaultEngine(t, faultInfoHold)
	removeLeftoversAfter(t, e)
	t0 := time.Now()
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_DOCKER_SOCKET"] = e.sock
		env["RUNNER_CONTAINER_RUNTIME"] = "" // 비면 넘기지 않는다(spawn) — Docker 의 기본을 엔진에 묻게
	})
	if took := time.Since(t0); took > 7*time.Second {
		t.Fatalf("/info 가 붙잡힌 동안 뜰 때의 /health 가 %v 걸렸다(7초 안이어야 한다)\n%s", took.Round(time.Millisecond), e)
	}
	// 실행 하나가 /info 에 붙잡히게 한다(뜰 때 물은 것이 있어도 — 그것이 기한으로 끝난 뒤 실행이 다시 묻는다).
	h0 := e.hit(faultInfoHold)
	body, _ := json.Marshal(runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body())
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go func() { _, _ = r.postRaw(ctx, "/runs", body, map[string]string{"X-Runner-Secret": r.secret}) }()
	deadline := time.Now().Add(10 * time.Second)
	for e.hit(faultInfoHold) == h0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if e.hit(faultInfoHold) == 0 {
		t.Fatalf("전제가 틀렸다 — 러너가 엔진의 /info 를 묻지 않았다(RUNNER_CONTAINER_RUNTIME 이 비면 묻는다)\n%s", e)
	}
	if e.hit(faultInfoHold) == h0 {
		t.Logf("(실행이 10초 안에 /info 를 새로 묻지 않았다 — 뜰 때 물은 것이 붙잡힌 채로 본다)")
	}
	time.Sleep(300 * time.Millisecond)
	c := &http.Client{Timeout: 7 * time.Second}
	start := time.Now()
	resp, err := c.Get("http://" + r.addr + "/health")
	if err != nil {
		t.Fatalf("/info 가 붙잡힌 동안 /health 가 7초 안에 답하지 않았다(%v): %v\n%s", time.Since(start).Round(time.Millisecond), err, e)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 && resp.StatusCode != 503 {
		t.Fatalf("/health = %d, want 200 이나 503", resp.StatusCode)
	}
	t.Logf("/health 가 %v 에 %d 로 답했다\n%s", time.Since(start).Round(time.Millisecond), resp.StatusCode, e)
	e.unhold()
}

// 명세 §17 "어제 파일이 깨져도 뜬다": 하루 파일(usage-YYYY-MM-DD.log — README 에 적힌 이름)이 지나치게 긴 줄이어도 러너는 뜨고 ·
// /usage 가 200 · 실행이 된다 · WARN 줄을 남긴다. 날짜는 어제 · 오늘 · 내일 세 날(이 PC 의 지역 시각과 UTC 모두)에 넣어
// 러너가 쓰는 시간대와 자정의 경계에 기대지 않는다.
func TestStartup_하루_파일에_지나치게_긴_줄이_있어도_뜨고_usage와_실행이_된다(t *testing.T) {
	long := strings.Repeat("\x00", 70000)
	cases := []struct {
		name    string
		content string
	}{
		{"한 줄이 70000바이트의 NUL", long},
		{"맞는 줄 사이에 긴 줄", fmt.Sprintf("start %d\n%s\nend %d passed\n", time.Now().Add(-time.Minute).Unix(), strings.Repeat("x", 70000), time.Now().Add(-time.Minute).Unix())},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			state := t.TempDir()
			now := time.Now()
			seen := map[string]bool{}
			for _, loc := range []*time.Location{time.Local, time.UTC} {
				for _, day := range []int{-1, 0, 1} {
					name := "usage-" + now.In(loc).AddDate(0, 0, day).Format("2006-01-02") + ".log"
					if seen[name] {
						continue
					}
					seen[name] = true
					if err := os.WriteFile(filepath.Join(state, name), []byte(c.content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			r := startRunner(t, func(env map[string]string) { env["RUNNER_STATE_DIR"] = state })
			if code, _, _ := r.get(t, "/usage", map[string]string{"X-Runner-Settings-Secret": r.settings}); code != 200 {
				t.Fatalf("/usage = %d, want 200", code)
			}
			healthyAfter(t, r)
			if code, _, _ := r.get(t, "/usage", map[string]string{"X-Runner-Settings-Secret": r.settings}); code != 200 {
				t.Fatalf("실행 뒤 /usage = %d, want 200", code)
			}
			if !strings.Contains(r.out.String(), "WARN") {
				t.Errorf("건너뛴 줄의 WARN 줄이 없다:\n%s", tail(r.out.String(), 2000))
			}
		})
	}
}
