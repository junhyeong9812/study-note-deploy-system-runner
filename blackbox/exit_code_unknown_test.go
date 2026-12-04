package blackbox_test

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// 명세 §28 · 리뷰 1차의 반영(메인의 판정 — 종료 코드를 모를 때): 엔진이 명령의 종료 코드를 알려 주지 못하면
// Python(종료 코드를 보지 않는다)은 결과대로 passed 그대로이고, Node 는 결과가 전부 통과여도 incomplete/tool_failed 다.
// 두 경우 모두 그 까닭이 WARN 한 줄로 로그에 남는다(요청의 추적 ID · language 가 실리고 비밀값 · 제출의 내용은 실리지 않는다).
// 응답의 꼴(칸들)은 고장이 없을 때와 같다. WARN 줄의 글자는 구현의 것이라 통째로 박지 않는다 — 수준 · 추적 ID · `language=` ·
// (엔진이 까닭을 준 고장이면) 엔진의 까닭만 본다. 가짜 엔진의 고장 = faultengine_test.go 의 exec-inspect-500 · exec-inspect-running ·
// exec-inspect-null(끝났는데 종료 코드가 비었다 — 모름이다 · 리뷰 2차) · exec-inspect-forged(까닭에 줄바꿈 뒤 지어낸 로그 줄 — 리뷰 2차).
func TestEngineFault_종료_코드를_모르면_Python은_passed_Node는_tool_failed이고_까닭이_WARN으로_남는다(t *testing.T) {
	ensureNodeImage(t)
	e := newFaultEngine(t, faultNone)
	removeLeftoversAfter(t, e)
	r := startRunner(t, func(env map[string]string) {
		nodeEnv(env)
		env["RUNNER_DOCKER_SOCKET"] = e.sock
	})
	marker := "SUBMISSION-CONTENT-" + randHex(8)
	languages := []struct {
		language, wantStatus, wantReason string
		request                          langReq
	}{
		{pythonLang, "passed", "", langReq{Language: pythonLang, Mode: "judge", Expected: []string{"test_one::test_ok"},
			Files: []file{f("answer.py", "# "+marker+"\ndef value():\n    return 1\n")}, Tests: dir(t, "tiny/tests")}},
		{javascriptLang, "incomplete", "tool_failed", langReq{Language: javascriptLang, Mode: "judge", Expected: prefixed("mathutil.test.mjs", mathutilNames),
			Files: merge(dir(t, "node/js/solution"), f("notes.txt", marker)), Tests: dir(t, "node/js/tests")}},
	}
	faults := []struct {
		fault, engineReason string
		forged              bool // 까닭에 줄바꿈 뒤 지어낸 로그 줄이 든다
	}{
		{faultExecInspect500, execInspectFailure, false},
		{faultExecInspectRunning, "", false}, // 엔진이 까닭을 주지 않는다(아직 돈다고만 답한다)
		{faultExecInspectNull, "", false},    // 끝났다면서 종료 코드가 비었다 — 0 으로 읽지 않는다(리뷰 2차)
		{faultExecInspectForged, "first line", true},
	}
	for _, l := range languages {
		// 대조: 고장 없이는 passed — 응답의 칸을 기억한다.
		e.setFault(faultNone)
		control := r.runLang(t, l.request)
		expectStatus(t, control, "passed", 200)
		controlKeys := responseKeys(t, control)
		for _, fc := range faults {
			t.Run(l.language+"/"+fc.fault, func(t *testing.T) {
				e.setFault(fc.fault)
				defer e.setFault(faultNone)
				before := e.hit(fc.fault)
				id := "bb-exit-" + randHex(6)
				logStart := len(r.out.String())
				got := r.sendWith(t, l.request.body(), map[string]string{"X-Request-Id": id})
				if e.hit(fc.fault) == before {
					t.Fatalf("전제가 틀렸다 — 러너가 명령의 종료 코드를 묻지 않아 고장이 끼워지지 않았다\n%s", e)
				}
				expectStatus(t, got, l.wantStatus, 200)
				if got.Reason != l.wantReason {
					t.Fatalf("reason = %q, want %q\n%s", got.Reason, l.wantReason, got)
				}
				if len(got.Tests) != len(control.Tests) {
					t.Fatalf("테스트마다의 줄 %d개, want %d개(결과는 그대로 읽는다)", len(got.Tests), len(control.Tests))
				}
				if keys := responseKeys(t, got); !reflect.DeepEqual(keys, controlKeys) {
					t.Fatalf("응답의 칸이 달라졌다: %v, want %v", keys, controlKeys)
				}
				var warn string
				waitFor(t, 3*time.Second, "추적 ID 와 language="+l.language+" 가 실린 WARN 줄", func() bool {
					for _, line := range strings.Split(r.out.String(), "\n") {
						if strings.Contains(line, "WARN") && strings.Contains(line, id) && strings.Contains(line, "language="+l.language) {
							warn = line
							return true
						}
					}
					return false
				})
				if fc.engineReason != "" && !strings.Contains(warn, fc.engineReason) {
					t.Errorf("WARN 줄에 엔진의 까닭(%q)이 없다: %s", fc.engineReason, warn)
				}
				// 리뷰 2차: 엔진의 글에 줄바꿈이 들어도 로그 줄을 지어내지 못한다 — 까닭은 WARN 한 줄 안에 있다(줄바꿈을 어떻게 바꿔 싣는지는 구현의 것).
				if fc.forged {
					for _, line := range strings.Split(r.out.String()[logStart:], "\n") { // 이 요청 뒤에 나온 줄만
						if strings.HasPrefix(strings.TrimSpace(line), "INFO forged") {
							t.Fatalf("엔진의 글이 로그 줄을 지어냈다: %q", line)
						}
					}
				}
				for _, secret := range []string{r.secret, r.settings} {
					if strings.Contains(warn, secret) {
						t.Errorf("WARN 줄에 비밀값이 실렸다: %s", warn)
					}
				}
				if strings.Contains(r.out.String(), marker) {
					t.Fatalf("러너의 로그에 제출의 내용이 실렸다")
				}
			})
		}
	}
	waitNoOwnContainers(t, 5*time.Second)
}

// responseKeys 는 응답 몸의 최상위 칸 이름(정렬).
func responseKeys(t *testing.T, got runResp) []string {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal(got.raw, &body); err != nil {
		t.Fatalf("응답이 JSON 객체가 아니다: %v\n%s", err, got)
	}
	keys := make([]string, 0, len(body))
	for key := range body {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
