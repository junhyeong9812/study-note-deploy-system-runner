package blackbox_test

import (
	"reflect"
	"sort"
	"testing"
)

// 명세 §16 "거절 목록: __pycache__/(어느 깊이든) · *.pyc · *.pyo 를 더한다(지금은 UTF-8 검사에 우연히 걸린다)".
// 내용은 UTF-8 로 읽히는 글로 둔다 — not_utf8 에 우연히 걸리지 않고 거절 목록 자체를 본다.
func TestRuns_바이트코드_파일과_pycache_폴더는_어느_깊이든_rejected(t *testing.T) {
	r := shared(t)
	sol := dir(t, "tiny/solution")
	tests := dir(t, "tiny/tests")
	const text = "x = 1\n" // UTF-8
	cases := []struct {
		name string
		add  []file
		want []string
	}{
		{"루트의 __pycache__/x.cpython-312.pyc", []file{f("__pycache__/x.cpython-312.pyc", text)}, []string{"__pycache__/x.cpython-312.pyc"}},
		{"깊은 곳의 __pycache__/(.pyc 가 아닌 파일)", []file{f("lib/deep/__pycache__/notes.txt", text)}, []string{"lib/deep/__pycache__/notes.txt"}},
		{"a.pyc", []file{f("a.pyc", text)}, []string{"a.pyc"}},
		{"a.pyo", []file{f("a.pyo", text)}, []string{"a.pyo"}},
		{"깊은 곳의 *.pyc", []file{f("pkg/m.pyc", text)}, []string{"pkg/m.pyc"}},
		{"여럿이면 전부 보인다", []file{f("__pycache__/answer.cpython-312.pyc", text), f("a.pyo", text), f("pkg/ok.py", text)}, []string{"__pycache__/answer.cpython-312.pyc", "a.pyo"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.run(t, runReq{Mode: "baseline", Files: merge(sol, c.add...), Tests: tests})
			})
			expectStatus(t, got, "rejected", 422)
			paths := append([]string{}, got.RejectedPaths...)
			sort.Strings(paths)
			if !reflect.DeepEqual(paths, c.want) {
				t.Fatalf("rejected_paths = %v, want %v", paths, c.want)
			}
		})
	}
}

// 명세 §16 "baseline 에 expected_tests: null 도 준 것이다 → 422"(TESTING.md: baseline 에 주면 422 bad_expected_tests).
func TestRuns_baseline에_expected_tests_null을_주면_422_bad_expected_tests(t *testing.T) {
	r := shared(t)
	body := runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body()
	body["expected_tests"] = nil // JSON null
	var got runResp
	expectNoContainer(t, func() { got = r.send(t, body) })
	expectStatus(t, got, "invalid_input", 422)
	if got.Reason != "bad_expected_tests" {
		t.Fatalf("reason = %q, want bad_expected_tests\n%s", got.Reason, got)
	}
}
