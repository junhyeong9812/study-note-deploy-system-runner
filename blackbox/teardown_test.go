package blackbox_test

import (
	"reflect"
	"sort"
	"testing"
)

// 명세 §16 "teardown 의 실패": 같은 이름이 둘이고 그 하나가 pytest 의 teardown 오류(<error message="failed on teardown …">)일 때만
// 하나로 합친다(결과는 error — 통과가 아니다). 그래서 status 는 incomplete/duplicate_tests 가 아니라 failed.
// 그 밖의 중복은 지금처럼 incomplete/duplicate_tests(대조).
func TestJudge_fixture_정리의_실패는_중복이_아니라_그_테스트의_error로_합쳐_failed(t *testing.T) {
	r := shared(t)
	sol := dir(t, "tiny/solution")
	cases := []struct {
		name   string
		tests  string
		target string // 정리가 실패하는 테스트
		other  string
	}{
		{"(가) 본문은 통과 · 정리가 실패", "judge/teardown-pass/tests", "test_td::test_body_ok", "test_td::test_plain"},
		{"(나) 본문도 실패 · 정리도 실패", "judge/teardown-fail/tests", "test_tdf::test_body_bad", "test_tdf::test_plain"},
	}
	for _, c := range cases {
		for _, mode := range []string{"judge", "baseline"} {
			t.Run(c.name+" — "+mode, func(t *testing.T) {
				q := runReq{Mode: mode, Files: sol, Tests: dir(t, c.tests), Limit: 20}
				if mode == "judge" {
					q.Expected = []string{c.other, c.target}
				}
				got := r.run(t, q)
				expectStatus(t, got, "failed", 200)
				if want := []string{c.other, c.target}; !reflect.DeepEqual(got.names(), sortedCopy(want)) {
					t.Fatalf("테스트의 줄 = %v, want 이름마다 한 줄 %v\n%s", got.names(), sortedCopy(want), got)
				}
				if o := got.outcome(c.target); o != "error" {
					t.Fatalf("%s 의 outcome = %q, want error (한 줄로 합쳐짐)\n%s", c.target, o, got)
				}
				if o := got.outcome(c.other); o != "passed" {
					t.Fatalf("%s 의 outcome = %q, want passed", c.other, o)
				}
			})
		}
	}

	t.Run("대조: 진짜 중복(같은 테스트를 두 번 돌림)은 여전히 incomplete/duplicate_tests", func(t *testing.T) {
		got := r.run(t, runReq{Mode: "baseline", Files: sol, Tests: dir(t, "judge/dup/tests"), Limit: 20})
		expectStatus(t, got, "incomplete", 200)
		if got.Reason != "duplicate_tests" {
			t.Fatalf("reason = %q, want duplicate_tests\n%s", got.Reason, got)
		}
	})
}

func sortedCopy(s []string) []string {
	c := append([]string{}, s...)
	sort.Strings(c)
	return c
}
