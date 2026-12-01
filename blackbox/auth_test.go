package blackbox_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// 명세 §14 "부르는 쪽은 backend 뿐: 비밀값이 틀리면 401(몸을 읽기 전에)".
func TestRuns_비밀값이_없거나_틀리면_401이고_컨테이너가_뜨지_않는다(t *testing.T) {
	r := shared(t)
	body, _ := json.Marshal(runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body())
	cases := map[string]map[string]string{
		"없음":  {},
		"틀림":  {"X-Runner-Secret": "wrong-" + r.secret},
		"빈 값": {"X-Runner-Secret": ""},
		"설정용 비밀값으로는 실행 못 함": {"X-Runner-Secret": r.settings},
	}
	for name, hdr := range cases {
		t.Run(name, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				var err error
				got, err = r.postRaw(context.Background(), "/runs", body, hdr)
				if err != nil {
					t.Fatal(err)
				}
			})
			expectStatus(t, got, "unauthorized", 401)
		})
	}
}

// 명세 §14 "401(몸을 읽기 전에)" — 몸을 다 보내지 않아도 401 이 바로 온다.
func TestRuns_비밀값이_틀리면_몸을_다_받기_전에_401을_낸다(t *testing.T) {
	r := shared(t)
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// 1MB 를 보내겠다고 하고 몸은 한 바이트도 보내지 않는다.
	fmt.Fprintf(conn, "POST /runs HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nX-Runner-Secret: wrong\r\nContent-Length: %d\r\n\r\n", 1<<20)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatalf("몸을 보내기 전에는 응답이 오지 않았다(몸을 다 읽은 뒤에 비밀값을 보는가?): %v", err)
	}
	if resp.StatusCode != 401 {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
}

// 명세 §14 "GET /health(비밀값 없이 — 살아 있는가 · 지금 도는 수 · 런타임 이름 · 이미지가 있는가)" · §15 leaked_containers.
func TestHealth_비밀값_없이_답하고_도는_수_런타임_이미지를_보인다(t *testing.T) {
	r := shared(t)
	m := r.health(t)
	if m["status"] != "ok" {
		t.Errorf("status = %v, want ok", m["status"])
	}
	if _, ok := m["running"].(float64); !ok {
		t.Errorf("running 이 수가 아니다: %v", m["running"])
	}
	if m["image_present"] != true {
		t.Errorf("image_present = %v, want true", m["image_present"])
	}
	if v, ok := m["leaked_containers"].(float64); !ok || v != 0 {
		t.Errorf("leaked_containers = %v, want 0", m["leaked_containers"])
	}
	want, err := dockerOut("info", "--format", "{{.DefaultRuntime}}")
	if err != nil {
		t.Fatal(err)
	}
	if m["runtime"] != want {
		t.Errorf("runtime = %v, want Docker 의 기본 %q (RUNNER_CONTAINER_RUNTIME 이 비면 기본)", m["runtime"], want)
	}
}

// 명세 §14 "GET /usage(설정용 비밀값 — 오늘 · 최근 한 시간의 실행 수와 결과별 수, 내용은 없다)".
func TestUsage_설정용_비밀값만_받고_오늘과_한_시간의_결과별_수를_내용_없이_보인다(t *testing.T) {
	r := startRunner(t, nil)
	marker := "CONTENT-MARKER-" + randHex(6)
	pass := r.run(t, runReq{Mode: "baseline", Files: merge(dir(t, "tiny/solution"), f("note.txt", marker)), Tests: dir(t, "tiny/tests")})
	expectStatus(t, pass, "passed", 200)
	fail := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/starter"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, fail, "failed", 200)
	// 컨테이너를 띄우지 않은 요청(입력 틀림 · 거절)은 실행으로 세지 않는다.
	expectStatus(t, r.run(t, runReq{Mode: "nope", Tests: dir(t, "tiny/tests")}), "invalid_input", 422)
	expectStatus(t, r.run(t, runReq{Mode: "baseline", Files: []file{f("conftest.py", "x = 1\n")}, Tests: dir(t, "tiny/tests")}), "rejected", 422)

	for name, hdr := range map[string]map[string]string{
		"없음":      nil,
		"실행용 비밀값": {"X-Runner-Settings-Secret": r.secret},
		"틀림":      {"X-Runner-Settings-Secret": "wrong"},
	} {
		if code, _, _ := r.get(t, "/usage", hdr); code != 401 {
			t.Errorf("/usage (%s) = %d, want 401", name, code)
		}
	}
	code, m, _ := r.get(t, "/usage", map[string]string{"X-Runner-Settings-Secret": r.settings})
	if code != 200 {
		t.Fatalf("/usage = %d", code)
	}
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), marker) {
		t.Fatalf("/usage 에 제출의 내용이 실렸다: %s", raw)
	}
	for _, window := range []string{"today", "last_hour"} {
		w, _ := m[window].(map[string]any)
		if w == nil {
			t.Fatalf("/usage 에 %s 가 없다: %s", window, raw)
		}
		by, _ := w["by_status"].(map[string]any)
		if num(w["total"]) != 2 || num(by["passed"]) != 1 || num(by["failed"]) != 1 {
			t.Errorf("%s = %v, want total 2 · passed 1 · failed 1", window, w)
		}
	}
}

// 명세 §15 "설정의 표면": RUNNER_ADDR · RUNNER_SECRET 은 필수 — 없으면 뜨지 않는다.
func TestStartup_RUNNER_SECRET이나_RUNNER_ADDR가_없으면_뜨지_않는다(t *testing.T) {
	startRunner(t, nil) // 대조: 둘 다 있으면 뜬다
	for _, missing := range []string{"RUNNER_SECRET", "RUNNER_ADDR"} {
		t.Run(missing, func(t *testing.T) {
			env := baseEnv(t.TempDir())
			addr, _ := freeAddr()
			env["RUNNER_ADDR"] = addr
			delete(env, missing)
			cmd := exec.Command(runnerBin)
			cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
			for k, v := range env {
				cmd.Env = append(cmd.Env, k+"="+v)
			}
			done := make(chan error, 1)
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			go func() { done <- cmd.Wait() }()
			select {
			case err := <-done:
				if err == nil {
					t.Fatalf("%s 없이 종료 코드 0 으로 끝났다 — 실패로 끝나야 한다", missing)
				}
			case <-time.After(5 * time.Second):
				_ = cmd.Process.Kill()
				<-done
				t.Fatalf("%s 없이 5초 넘게 떠 있었다", missing)
			}
		})
	}
}
