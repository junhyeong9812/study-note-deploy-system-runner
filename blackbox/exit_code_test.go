package blackbox_test

import "testing"

// 명세 §28 "종료 코드는 낮추는 데에만 · Python 은 이 칸이 꺼져 있다(지금 그대로)": 결과는 전부 통과인데 pytest 의 종료 코드가 1 인
// 제출(풀이가 atexit 로 os._exit(1))은 Python 에서 passed 그대로다(옛 판과 같다 — 리뷰 1차의 재현).
// Node 의 반대쪽(tool_failed)은 node_judge_test.go 의 TestNode_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed.
func TestPython_결과는_전부_통과면_종료_코드가_0이_아니어도_passed(t *testing.T) {
	r := shared(t)
	for _, mode := range []string{"judge", "baseline"} {
		t.Run(mode, func(t *testing.T) {
			q := runReq{Mode: mode, Files: dir(t, "subs/atexit-exit1"), Tests: dir(t, "tiny/tests")}
			if mode == "judge" {
				q.Expected = []string{"test_one::test_ok"}
			}
			id := "bb-exit1-" + randHex(6)
			got := r.sendWith(t, q.body(), map[string]string{"X-Request-Id": id})
			expectStatus(t, got, "passed", 200)
			if got.Reason != "" {
				t.Fatalf("reason = %q, want 빔\n%s", got.Reason, got)
			}
			// 전제: 이 실행의 종료 코드가 실제로 0 이 아니었다(실행 줄의 exit_code= — 리뷰 2차. testdata 가 우연히 0 으로 끝나면 이 테스트는 아무것도 지키지 않는다).
			waitForRunLine(t, r, id, "exit_code=1")
		})
	}
}
