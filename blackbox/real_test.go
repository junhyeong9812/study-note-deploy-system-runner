package blackbox_test

import (
	"testing"
)

// 명세 §5 "문제마다 모범 답안은 테스트를 전부 통과하고, 시작 코드는 통과하지 못한다" · §14 P1-1 "P0 의 두 문제" ·
// §15 baseline → judge. 테스트 쪽의 conftest.py 는 거절하지 않는다.
// 문제의 사본: testdata/real/<문제>/{starter,solution,tests} (practice.json 의 time_limit_seconds = 60).
func TestRealProblems_모범_답안은_passed_시작_코드는_failed(t *testing.T) {
	r := shared(t)
	for _, p := range []string{"boundary-search", "lru-cache"} {
		t.Run(p, func(t *testing.T) {
			tests := dir(t, "real/"+p+"/tests")
			base := r.run(t, runReq{Mode: "baseline", Files: dir(t, "real/"+p+"/solution"), Tests: tests, Limit: 60})
			expectStatus(t, base, "passed", 200)
			names := base.names()
			if len(names) < 10 {
				t.Fatalf("baseline 의 테스트가 %d개뿐이다", len(names))
			}

			starter := r.run(t, runReq{Mode: "judge", Files: dir(t, "real/"+p+"/starter"), Tests: tests, Expected: names, Limit: 60})
			expectStatus(t, starter, "failed", 200)
			// 수집 오류가 아니라 실패다 — 기대한 이름이 모두 결과에 있다.
			if got := starter.names(); len(got) != len(names) {
				t.Fatalf("시작 코드의 결과 %d개, want %d개(수집 오류가 아니라 테스트마다 실패여야 한다)", len(got), len(names))
			}
			failed := 0
			for _, x := range starter.Tests {
				if x.Outcome == "failed" || x.Outcome == "error" {
					failed++
				}
			}
			if failed == 0 {
				t.Fatal("시작 코드에서 실패한 테스트가 없다")
			}

			sol := r.run(t, runReq{Mode: "judge", Files: dir(t, "real/"+p+"/solution"), Tests: tests, Expected: names, Limit: 60})
			expectStatus(t, sol, "passed", 200)
		})
	}
}
