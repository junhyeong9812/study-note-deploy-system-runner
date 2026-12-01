package blackbox_test

import (
	"strings"
	"testing"
	"time"
)

// 명세 §14 "로그 · 관측: 접속 줄(추적 ID X-Request-Id 를 받아 싣는다) · 실행마다 한 줄(결과 · 걸린 시간 · 파일 수 — 제출의 내용은 싣지 않는다)".
// 러너의 표준 출력(과 표준 오류)에서 본다.
func TestLogging_추적_ID를_접속_줄과_실행_줄에_싣고_제출의_내용은_싣지_않는다(t *testing.T) {
	r := shared(t)
	id := "bb-" + randHex(8)
	marker := "SUBMISSION-CONTENT-" + randHex(8)
	// 표지를 모든 제출 파일에 넣는다(어느 파일의 내용을 실어도 잡히게).
	files := []file{f("answer.py", "# "+marker+"\ndef value():\n    return 1\n"), f("notes.txt", marker)}
	body := runReq{Mode: "baseline", Files: files, Tests: dir(t, "tiny/tests")}.body()
	got := r.sendWith(t, body, map[string]string{"X-Request-Id": id})
	expectStatus(t, got, "passed", 200)
	if h := got.header.Get("X-Request-Id"); h != id {
		t.Errorf("응답의 X-Request-Id = %q, want %q", h, id)
	}
	var lines []string
	waitFor(t, 3*time.Second, "러너의 출력에 추적 ID 가 실린 줄 둘(접속 · 실행)", func() bool {
		lines = nil
		for _, l := range strings.Split(r.out.String(), "\n") {
			if strings.Contains(l, id) {
				lines = append(lines, l)
			}
		}
		return len(lines) >= 2
	})
	runLine := false
	for _, l := range lines {
		if strings.Contains(l, "passed") {
			runLine = true
		}
	}
	if !runLine {
		t.Errorf("추적 ID 와 결과(passed)가 함께 실린 실행 줄이 없다: %q", lines)
	}
	if strings.Contains(r.out.String(), marker) {
		t.Fatalf("러너의 로그에 제출의 내용이 실렸다")
	}

	hid := "bb-health-" + randHex(4)
	if code, _, h := r.get(t, "/health", map[string]string{"X-Request-Id": hid}); code != 200 || h.Get("X-Request-Id") != hid {
		t.Errorf("/health 의 X-Request-Id = %q", h.Get("X-Request-Id"))
	}
	waitFor(t, 3*time.Second, "/health 의 접속 줄에 추적 ID", func() bool { return strings.Contains(r.out.String(), hid) })
}
