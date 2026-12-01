package blackbox_test

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

// 명세 §14 "판정(종료 코드를 믿지 않는다)" · §15 "판정의 대조" · "기대 목록의 출처(mode)".
// 테스트 이름 = JUnit 의 classname + "::" + name (TESTING.md "정한 것").
func TestJudge_판정의_표(t *testing.T) {
	r := shared(t)
	sol := dir(t, "tiny/solution")
	cases := []struct {
		name     string
		mode     string
		files    []file
		tests    string
		expected []string
		status   string
		reason   string
	}{
		{"전부 통과 — judge", "judge", sol, "judge/two/tests", []string{"test_two::test_a", "test_two::test_b"}, "passed", ""},
		{"전부 통과 — baseline", "baseline", sol, "judge/two/tests", nil, "passed", ""},
		{"실패가 있다 — judge", "judge", dir(t, "tiny/starter"), "tiny/tests", []string{"test_one::test_ok"}, "failed", ""},
		{"실패가 있다 — baseline", "baseline", dir(t, "tiny/starter"), "tiny/tests", nil, "failed", ""},
		{"건너뜀 — judge(이름은 다 맞다)", "judge", sol, "judge/skip/tests", []string{"test_skip::test_pass", "test_skip::test_skip"}, "incomplete", "skipped"},
		{"건너뜀 — baseline", "baseline", sol, "judge/skip/tests", nil, "incomplete", "skipped"},
		{"예상 실패(xfail) — judge", "judge", sol, "judge/xfail/tests", []string{"test_xfail::test_pass", "test_xfail::test_xfail"}, "incomplete", "skipped"},
		{"예상 실패(xfail) — baseline", "baseline", sol, "judge/xfail/tests", nil, "incomplete", "skipped"},
		{"테스트 0개 — judge", "judge", sol, "judge/empty/tests", []string{"test_empty::test_x"}, "incomplete", "no_tests"},
		{"테스트 0개 — baseline", "baseline", sol, "judge/empty/tests", nil, "incomplete", "no_tests"},
		{"빠진 이름", "judge", sol, "judge/two/tests", []string{"test_two::test_a", "test_two::test_b", "test_two::test_c"}, "incomplete", "missing_tests"},
		{"남는 이름", "judge", sol, "judge/two/tests", []string{"test_two::test_a"}, "incomplete", "unexpected_tests"},
		{"같은 이름 두 번 — judge", "judge", sol, "judge/dup/tests", []string{"test_dup::test_once"}, "incomplete", "duplicate_tests"},
		{"같은 이름 두 번 — baseline", "baseline", sol, "judge/dup/tests", nil, "incomplete", "duplicate_tests"},
		{"결과 파일 없음(풀이가 os._exit(0))", "judge", dir(t, "subs/exit0"), "tiny/tests", []string{"test_one::test_ok"}, "incomplete", "no_result"},
		{"결과 파일 없음(스스로 SIGKILL — 137 이어도 timeout · memory_exceeded 가 아니다)", "judge", dir(t, "subs/sigkill"), "tiny/tests", []string{"test_one::test_ok"}, "incomplete", "no_result"},
		{"결과 파일이 깨짐", "judge", dir(t, "subs/result-broken"), "tiny/tests", []string{"test_one::test_ok"}, "incomplete", "no_result"},
		{"결과 파일이 1MB 를 넘음(내용은 통과)", "judge", dir(t, "subs/result-big"), "tiny/tests", []string{"test_one::test_ok"}, "incomplete", "no_result"},
		{"결과 파일이 일반 파일이 아님(통과 XML 을 가리키는 링크)", "judge", dir(t, "subs/result-symlink"), "tiny/tests", []string{"test_one::test_ok"}, "incomplete", "no_result"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.run(t, runReq{Mode: c.mode, Files: c.files, Tests: dir(t, c.tests), Expected: c.expected, Limit: 20})
			expectStatus(t, got, c.status, 200)
			if got.Reason != c.reason {
				t.Fatalf("reason = %q, want %q\n%s", got.Reason, c.reason, got)
			}
		})
	}

	t.Run("수집 오류(풀이에 문법 오류)는 passed 도 failed 도 아니다", func(t *testing.T) {
		got := r.run(t, runReq{Mode: "judge", Files: dir(t, "subs/collect-error"), Tests: dir(t, "tiny/tests"), Expected: []string{"test_one::test_ok"}, Limit: 20})
		expectStatus(t, got, "incomplete", 200)
	})

	t.Run("결과 파일 시험의 대조: 같은 풀이에 손대지 않으면 passed", func(t *testing.T) {
		got := r.run(t, runReq{Mode: "judge", Files: sol, Tests: dir(t, "tiny/tests"), Expected: []string{"test_one::test_ok"}, Limit: 20})
		expectStatus(t, got, "passed", 200)
	})
}

// 명세 §15 "baseline … 응답의 테스트 이름이 기대 목록이 된다" — 그대로 judge 의 expected_tests 로 쓸 수 있다.
func TestJudge_baseline의_이름_목록을_judge의_expected_tests로_그대로_쓴다(t *testing.T) {
	r := shared(t)
	base := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "judge/two/tests")})
	expectStatus(t, base, "passed", 200)
	if want := []string{"test_two::test_a", "test_two::test_b"}; !reflect.DeepEqual(base.names(), want) {
		t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), want)
	}
	for _, x := range base.Tests {
		if x.Outcome != "passed" {
			t.Fatalf("%s 의 outcome = %q", x.Name, x.Outcome)
		}
	}
	got := r.run(t, runReq{Mode: "judge", Files: dir(t, "tiny/solution"), Tests: dir(t, "judge/two/tests"), Expected: base.names()})
	expectStatus(t, got, "passed", 200)
}

// 명세 §14 "응답에 테스트마다 {이름 · 통과/실패/오류/건너뜀 · 메시지(잘라서) · 걸린 시간} · 표준 출력의 끝부분 · 걸린 시간 · 덮인 경로 · 런타임 이름"
// · §15 "이 한계를 … 응답의 설명에 적는다".
func TestResponse_테스트마다의_줄과_출력_시간_런타임_설명을_싣는다(t *testing.T) {
	r := shared(t)
	got := r.run(t, runReq{Mode: "judge", Files: dir(t, "tiny/solution"), Tests: dir(t, "judge/mixed/tests"),
		Expected: []string{"test_mixed::test_pass", "test_mixed::test_fail", "test_mixed::test_error"}})
	expectStatus(t, got, "failed", 200)
	want := map[string]string{"test_mixed::test_pass": "passed", "test_mixed::test_fail": "failed", "test_mixed::test_error": "error"}
	for name, outcome := range want {
		if o := got.outcome(name); o != outcome {
			t.Errorf("%s: outcome = %q, want %q", name, o, outcome)
		}
	}
	for _, x := range got.Tests {
		if x.DurationSeconds == nil || *x.DurationSeconds < 0 {
			t.Errorf("%s: duration_seconds = %v", x.Name, x.DurationSeconds)
		}
		switch x.Outcome {
		case "failed":
			if !strings.Contains(x.Message, "MMMM") {
				t.Errorf("실패 메시지에 단언의 글이 없다: %.200q", x.Message)
			}
			if len(x.Message) > 4096 || !utf8.ValidString(x.Message) {
				t.Errorf("메시지는 4096바이트 이하의 UTF-8 로 잘려야 한다: %d바이트", len(x.Message))
			}
		case "error":
			if !strings.Contains(x.Message, "fixture broke") {
				t.Errorf("오류 메시지에 까닭이 없다: %.300q", x.Message)
			}
		}
	}
	if got.DurationSeconds == nil || *got.DurationSeconds <= 0 {
		t.Errorf("duration_seconds = %v", got.DurationSeconds)
	}
	if !strings.Contains(got.Output, "1 failed, 1 passed, 1 error") {
		t.Errorf("output 에 pytest 의 요약이 없다: %q", tail(got.Output, 300))
	}
	// 작은 출력은 자르지 않는다.
	small := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, small, "passed", 200)
	if small.OutputTruncated || !strings.Contains(small.Output, "1 passed") {
		t.Errorf("작은 출력: truncated=%v output=%q", small.OutputTruncated, tail(small.Output, 300))
	}
	rt, _ := dockerOut("info", "--format", "{{.DefaultRuntime}}")
	if got.Runtime != rt {
		t.Errorf("runtime = %q, want %q", got.Runtime, rt)
	}
	if got.OverwrittenPaths == nil || len(got.OverwrittenPaths) != 0 {
		t.Errorf("overwritten_paths = %v, want [] (빈 배열)", got.OverwrittenPaths)
	}
	if strings.TrimSpace(got.Notice) == "" {
		t.Errorf("notice(통과가 보장하는 범위의 설명)가 비었다")
	}
}
