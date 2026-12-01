package blackbox_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func validBody(t *testing.T) map[string]any {
	return runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body()
}

func withFiles(t *testing.T, files ...file) map[string]any {
	b := validBody(t)
	b["files"] = append(dir(t, "tiny/solution"), files...)
	return b
}

func manyFiles(n int, prefix string) []file {
	var out []file
	for i := 0; i < n; i++ {
		out = append(out, f(fmt.Sprintf("%s%03d.txt", prefix, i), "x"))
	}
	return out
}

func deepPath(depth int) string {
	segs := make([]string, depth)
	for i := range segs {
		segs[i] = fmt.Sprintf("d%d", i)
	}
	segs[depth-1] = "leaf.txt"
	return strings.Join(segs, "/")
}

// 명세 §14 "입력의 검사(틀리면 422 와 까닭 — 컨테이너를 띄우지 않는다)" 의 목록 하나하나.
func TestRuns_틀린_입력은_422와_까닭을_내고_컨테이너를_띄우지_않는다(t *testing.T) {
	r := shared(t)
	big := strings.Repeat("a", 256<<10+1)
	quarter := strings.Repeat("b", 256<<10)
	cases := []struct {
		name   string
		reason string
		body   func() map[string]any
	}{
		{"파일 201개(제출+테스트)", "too_many_files", func() map[string]any {
			return withFiles(t, manyFiles(201-len(dir(t, "tiny/solution"))-len(dir(t, "tiny/tests")), "f")...)
		}},
		{"하나가 256KB+1", "file_too_large", func() map[string]any { return withFiles(t, f("big.txt", big)) }},
		{"합이 2MB 를 넘음(하나하나는 256KB 이하)", "total_too_large", func() map[string]any {
			var fs []file
			for i := 0; i < 8; i++ {
				fs = append(fs, f(fmt.Sprintf("q%d.txt", i), quarter))
			}
			return withFiles(t, fs...) // 8 × 256KB = 2MB + 풀이 · 테스트 > 2MB
		}},
		{"경로 조각에 허용 밖 글자(공백)", "bad_path", func() map[string]any { return withFiles(t, f("a b.py", "x")) }},
		{"경로 조각에 허용 밖 글자(한글)", "bad_path", func() map[string]any { return withFiles(t, f("가.py", "x")) }},
		{"경로 조각에 역슬래시", "bad_path", func() map[string]any { return withFiles(t, f(`a\b.py`, "x")) }},
		{"점으로 시작하는 조각", "bad_path", func() map[string]any { return withFiles(t, f("pkg/.hidden.py", "x")) }},
		{"..", "bad_path", func() map[string]any { return withFiles(t, f("pkg/../answer2.py", "x")) }},
		{"절대 경로", "bad_path", func() map[string]any { return withFiles(t, f("/etc/answer.py", "x")) }},
		{"빈 경로", "bad_path", func() map[string]any { return withFiles(t, f("", "x")) }},
		{"빈 조각(//)", "bad_path", func() map[string]any { return withFiles(t, f("pkg//a.py", "x")) }},
		{"깊이 33", "path_too_deep", func() map[string]any { return withFiles(t, f(deepPath(33), "x")) }},
		{"같은 경로 두 번(제출 안)", "path_conflict", func() map[string]any { return withFiles(t, f("dup.py", "x"), f("dup.py", "y")) }},
		{"같은 경로 두 번(테스트 안)", "path_conflict", func() map[string]any {
			b := validBody(t)
			b["tests"] = append(dir(t, "tiny/tests"), dir(t, "tiny/tests")...)
			return b
		}},
		{"파일이자 폴더", "path_conflict", func() map[string]any { return withFiles(t, f("pkg", "x"), f("pkg/a.py", "y")) }},
		{"대소문자만 다른 경로", "case_conflict", func() map[string]any { return withFiles(t, f("Answer.py", "x")) }},
		{"대소문자만 다른 폴더", "case_conflict", func() map[string]any { return withFiles(t, f("pkg/a.py", "x"), f("PKG/b.py", "y")) }},
		{"UTF-8 아님", "not_utf8", func() map[string]any {
			return withFiles(t, file{Path: "bin.py", ContentBase64: base64.StdEncoding.EncodeToString([]byte{0xff, 0xfe, 0x00})})
		}},
		{"base64 아님", "bad_base64", func() map[string]any {
			return withFiles(t, file{Path: "x.py", ContentBase64: "!!!not base64!!!"})
		}},
		{"time_limit_seconds 0", "bad_time_limit", func() map[string]any { b := validBody(t); b["time_limit_seconds"] = 0; return b }},
		{"time_limit_seconds 301", "bad_time_limit", func() map[string]any { b := validBody(t); b["time_limit_seconds"] = 301; return b }},
		{"time_limit_seconds 없음", "bad_time_limit", func() map[string]any { b := validBody(t); delete(b, "time_limit_seconds"); return b }},
		{"judge 에 expected_tests 없음", "bad_expected_tests", func() map[string]any { b := validBody(t); b["mode"] = "judge"; return b }},
		{"judge 에 expected_tests 0개", "bad_expected_tests", func() map[string]any {
			b := validBody(t)
			b["mode"], b["expected_tests"] = "judge", []string{}
			return b
		}},
		{"judge 에 expected_tests 2001개", "bad_expected_tests", func() map[string]any {
			b := validBody(t)
			var names []string
			for i := 0; i < 2001; i++ {
				names = append(names, fmt.Sprintf("test_one::test_%d", i))
			}
			b["mode"], b["expected_tests"] = "judge", names
			return b
		}},
		{"expected_tests 에 같은 이름 두 번", "bad_expected_tests", func() map[string]any {
			b := validBody(t)
			b["mode"], b["expected_tests"] = "judge", []string{"test_one::test_ok", "test_one::test_ok"}
			return b
		}},
		{"baseline 에 expected_tests", "bad_expected_tests", func() map[string]any {
			b := validBody(t)
			b["expected_tests"] = []string{"test_one::test_ok"}
			return b
		}},
		{"모르는 mode", "bad_mode", func() map[string]any { b := validBody(t); b["mode"] = "run"; return b }},
		{"mode 없음", "bad_mode", func() map[string]any { b := validBody(t); delete(b, "mode"); return b }},
		{"목록 밖의 language", "bad_language", func() map[string]any { b := validBody(t); b["language"] = "ruby"; return b }},
		{"language 대문자", "bad_language", func() map[string]any { b := validBody(t); b["language"] = "Python"; return b }},
		// 명세 §2 · §14 "요청의 글이 이미지 · 명령 · 마운트 · 런타임 · 상한을 바꾸지 못한다" — 모르는 칸은 받지 않는다.
		{"모르는 칸(image)", "unknown_field", func() map[string]any { b := validBody(t); b["image"] = "python:3.12-slim"; return b }},
		{"모르는 칸(command)", "unknown_field", func() map[string]any { b := validBody(t); b["command"] = []string{"sh"}; return b }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := c.body()
			var got runResp
			expectNoContainer(t, func() { got = r.send(t, body) })
			expectStatus(t, got, "invalid_input", 422)
			if got.Reason != c.reason {
				t.Fatalf("reason = %q, want %q\n%s", got.Reason, c.reason, got)
			}
		})
	}
	t.Run("JSON 아님", func(t *testing.T) {
		var got runResp
		expectNoContainer(t, func() {
			got, _ = r.postRaw(context.Background(), "/runs", []byte("{not json"), map[string]string{"X-Runner-Secret": r.secret})
		})
		expectStatus(t, got, "invalid_input", 422)
		if got.Reason != "bad_json" {
			t.Fatalf("reason = %q, want bad_json", got.Reason)
		}
	})
}

// 명세 §14 의 상한은 "까지"다 — 경계 바로 안쪽(파일 200개 · 하나 256KB · 합 2MB · 깊이 32 · 300초)은 받는다.
func TestRuns_상한의_안쪽_경계는_받는다(t *testing.T) {
	r := shared(t)
	tests := dir(t, "tiny/tests")
	sol := dir(t, "tiny/solution")
	size := func(fs []file) int {
		n := 0
		for _, x := range fs {
			b, _ := base64.StdEncoding.DecodeString(x.ContentBase64)
			n += len(b)
		}
		return n
	}
	files := append([]file{}, sol...)
	files = append(files, f(deepPath(32), "x"))
	for i := 0; i < 7; i++ {
		files = append(files, f(fmt.Sprintf("big%d.txt", i), strings.Repeat("b", 256<<10)))
	}
	filler := 200 - len(tests) - len(files) - 1
	files = append(files, manyFiles(filler, "fill")...)
	last := 2<<20 - size(tests) - size(files)
	if last <= 0 || last > 256<<10 {
		t.Fatalf("시험 준비가 틀렸다: last=%d", last)
	}
	files = append(files, f("last.txt", strings.Repeat("c", last)))
	if n := len(files) + len(tests); n != 200 || size(files)+size(tests) != 2<<20 {
		t.Fatalf("시험 준비가 틀렸다: %d개 %d바이트", n, size(files)+size(tests))
	}
	got := r.run(t, runReq{Mode: "baseline", Files: files, Tests: tests, Limit: 300})
	expectStatus(t, got, "passed", 200)

	// expected_tests 2,000개도 받는다(이름이 맞지 않으므로 판정은 incomplete).
	var names []string
	names = append(names, "test_one::test_ok")
	for i := 1; i < 2000; i++ {
		names = append(names, fmt.Sprintf("test_one::test_missing_%d", i))
	}
	got = r.run(t, runReq{Mode: "judge", Files: sol, Tests: tests, Expected: names, Limit: 1})
	expectStatus(t, got, "incomplete", 200)
	if got.Reason != "missing_tests" {
		t.Fatalf("reason = %q, want missing_tests", got.Reason)
	}
}

// 명세 §15 "요청 몸 4MB(넘으면 413 — 다 읽지 않는다)".
func TestRuns_요청_몸이_4MB를_넘으면_413(t *testing.T) {
	r := shared(t)
	pad := func(n int) []byte {
		// 모르는 mode 로 만들어, 413 이 아니면 422 bad_mode 가 나오게 한다.
		head := []byte(`{"mode":"nope","language":"python","time_limit_seconds":5,"files":[],"tests":[]}`)
		return append(head, bytes.Repeat([]byte(" "), n-len(head))...)
	}
	t.Run("정확히 4MB 는 받는다", func(t *testing.T) {
		got, err := r.postRaw(context.Background(), "/runs", pad(4<<20), map[string]string{"X-Runner-Secret": r.secret})
		if err != nil {
			t.Fatal(err)
		}
		expectStatus(t, got, "invalid_input", 422)
	})
	t.Run("4MB+1 은 413", func(t *testing.T) {
		var got runResp
		expectNoContainer(t, func() {
			var err error
			got, err = r.postRaw(context.Background(), "/runs", pad(4<<20+1), map[string]string{"X-Runner-Secret": r.secret})
			if err != nil {
				t.Fatal(err)
			}
		})
		expectStatus(t, got, "too_large", 413)
	})
	t.Run("100MB 를 보내겠다고 하면 다 받기 전에 413", func(t *testing.T) {
		conn, err := net.Dial("tcp", r.addr)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "POST /runs HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nX-Runner-Secret: %s\r\nContent-Length: %d\r\n\r\n", r.secret, 100<<20)
		go func() { // 5MB 만 보내고 멈춘다
			chunk := bytes.Repeat([]byte(" "), 64<<10)
			_, _ = conn.Write([]byte("{"))
			for i := 0; i < 80; i++ {
				if _, err := conn.Write(chunk); err != nil {
					return
				}
			}
		}()
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatalf("100MB 를 다 받기 전에는 응답이 오지 않았다: %v", err)
		}
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		if resp.StatusCode != 413 || m["status"] != "too_large" {
			t.Fatalf("= %d %v, want 413 too_large", resp.StatusCode, m)
		}
	})
}
