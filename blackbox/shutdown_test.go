package blackbox_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 명세 §16 "끊긴 까닭을 가른다": 러너가 내려가는 중(SIGTERM)이라 끊긴 실행은 503 runner_error(reason: shutting_down)의 JSON 을 쓴다
// (200 과 빈 몸이 아니다). 러너가 끝난 뒤 그 실행의 컨테이너 · 볼륨이 남지 않는다(§2 · §14 끝내기).
// 볼륨의 이름은 고장 없는 가짜 엔진이 엔진의 답에서 본다. 클라이언트가 끊은 경우는 cleanup_test.go 의 테스트 그대로.
func TestShutdown_SIGTERM이면_도는_실행은_503_runner_error_shutting_down이고_컨테이너와_볼륨이_남지_않는다(t *testing.T) {
	e := newFaultEngine(t, faultNone)
	removeLeftoversAfter(t, e)
	r := startRunner(t, func(env map[string]string) { env["RUNNER_DOCKER_SOCKET"] = e.sock })

	body, _ := json.Marshal(runReq{Mode: "baseline", Files: []file{f("answer.py", "SECONDS = 40\n")}, Tests: dir(t, "judge/sleep/tests"), Limit: 60}.body())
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
	case <-time.After(30 * time.Second):
		t.Fatal("SIGTERM 뒤 30초 안에 응답이 오지 않았다")
	}
	if got.err != nil {
		t.Fatalf("SIGTERM 뒤 응답 없이 끊겼다 — 503 runner_error(shutting_down)의 JSON 을 써야 한다: %v", got.err)
	}
	if !json.Valid(got.resp.raw) {
		t.Fatalf("응답의 몸이 JSON 이 아니다 — 503 runner_error(shutting_down)의 JSON 이어야 한다\n%s", got.resp)
	}
	expectStatus(t, got.resp, "runner_error", 503)
	if got.resp.Reason != "shutting_down" {
		t.Fatalf("reason = %q, want shutting_down\n%s", got.resp.Reason, got.resp)
	}

	select {
	case <-r.done:
	case <-time.After(30 * time.Second):
		t.Fatal("SIGTERM 뒤 30초 안에 러너가 끝나지 않았다")
	}
	if left := ownContainers(); len(left) != 0 {
		t.Fatalf("러너가 끝났는데 러너의 컨테이너가 남았다: %v", left)
	}
	vols := e.createdVolumes()
	if len(vols) == 0 {
		t.Logf("(러너가 볼륨을 만들지 않았다 — 볼륨은 볼 것이 없다)\n%s", e)
	}
	for _, v := range vols {
		if volumeExists(v) {
			t.Fatalf("러너가 끝났는데 그 실행의 볼륨 %s 가 남았다", v)
		}
	}
}

// 명세 §16 "몸을 읽다 실패하면 400 invalid_input(reason: bad_body)이고 접속 줄의 상태가 실제와 같다".
// Content-Length 보다 적게 보내고 쓰기 쪽을 닫는다(읽기 쪽은 열어 두어 응답을 받는다).
func TestRuns_몸을_보내다_끊기면_400_bad_body이고_접속_줄의_상태도_400(t *testing.T) {
	r := shared(t)
	id := "bb-trunc-" + randHex(6)
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	part := `{"mode":"baseline","language":"python"`
	fmt.Fprintf(conn, "POST /runs HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nX-Runner-Secret: %s\r\nX-Request-Id: %s\r\nContent-Length: %d\r\n\r\n%s",
		r.secret, id, len(part)+100, part)
	if err := conn.(*net.TCPConn).CloseWrite(); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	raw, _ := io.ReadAll(conn)
	resp := string(raw)

	// 접속 줄(통신 규약의 JSON 한 줄)의 status.
	var line map[string]any
	waitFor(t, 3*time.Second, "추적 ID 가 실린 접속 줄", func() bool {
		line = accessLine(r.out.String(), id)
		return line != nil
	})
	if st := num(line["status"]); st != 400 {
		t.Errorf("접속 줄의 status = %v, want 400 (몸을 다 받지 못한 요청이다)", line["status"])
	}
	if !strings.HasPrefix(resp, "HTTP/1.1 400 ") {
		t.Fatalf("응답 = %q, want HTTP 400", tail(resp, 500))
	}
	i := strings.Index(resp, "\r\n\r\n")
	var m map[string]any
	if i < 0 || json.Unmarshal([]byte(resp[i+4:]), &m) != nil {
		t.Fatalf("응답의 몸이 JSON 이 아니다: %q", tail(resp, 500))
	}
	if m["status"] != "invalid_input" || m["reason"] != "bad_body" {
		t.Fatalf("몸 = %v, want status invalid_input · reason bad_body", m)
	}
}

// accessLine 은 러너의 출력에서 request_id 가 id 인 JSON 접속 줄을 찾는다(없으면 nil).
func accessLine(out, id string) map[string]any {
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimSpace(l)
		if !strings.HasPrefix(l, "{") || !strings.Contains(l, id) {
			continue
		}
		var m map[string]any
		if json.Unmarshal([]byte(l), &m) == nil && m["request_id"] == id {
			return m
		}
	}
	return nil
}

func volumeExists(name string) bool {
	_, err := dockerOut("volume", "inspect", name)
	return err == nil
}

// removeLeftoversAfter 는 테스트가 끝나 러너가 내려간 뒤(startRunner 보다 먼저 불러야 그 뒤에 돈다) 남은 것을 직접 지운다:
// 이름이 runner- 로 시작하는 러너 표지의 컨테이너 · 가짜 엔진이 본 runner- 볼륨. 지운 것이 있으면 로그에 남긴다
// (판정은 각 테스트가 먼저 한다 — 이것은 다음 테스트와 TestMain 의 끝 검사를 위한 뒷정리다).
func removeLeftoversAfter(t *testing.T, e *faultEngine) {
	t.Helper()
	t.Cleanup(func() {
		e.setFault(faultNone)
		if left := ownContainers(); len(left) > 0 {
			t.Logf("뒷정리: 러너의 컨테이너 %v 를 직접 지운다", left)
			removeRunnerNamed(left)
		}
		for _, v := range e.createdVolumes() {
			if strings.HasPrefix(v, "runner-") && volumeExists(v) {
				t.Logf("뒷정리: 볼륨 %s 를 직접 지운다", v)
				_, _ = dockerOut("volume", "rm", "-f", v)
			}
		}
	})
}
