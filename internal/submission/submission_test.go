package submission

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func body(t *testing.T, files, tests []string) []byte {
	t.Helper()
	entries := func(paths []string) []map[string]string {
		list := []map[string]string{}
		for _, path := range paths {
			list = append(list, map[string]string{"path": path, "content_base64": base64.StdEncoding.EncodeToString([]byte("x = 1\n"))})
		}
		return list
	}
	encoded, err := json.Marshal(map[string]any{"mode": "baseline", "language": "python", "time_limit_seconds": 5, "files": entries(files), "tests": entries(tests)})
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestCheckPath_경로의_꼴(t *testing.T) {
	cases := map[string]Reason{
		"a.py": "", "pkg/sub/a_b-c.1.py": "",
		"": ReasonBadPath, "/a.py": ReasonBadPath, "a//b.py": ReasonBadPath, "a/": ReasonBadPath,
		"a b.py": ReasonBadPath, `a\b.py`: ReasonBadPath, "가.py": ReasonBadPath,
		".hidden": ReasonBadPath, "pkg/..": ReasonBadPath, "./a.py": ReasonBadPath,
		strings.Repeat("d/", 31) + "leaf.py": "", strings.Repeat("d/", 32) + "leaf.py": ReasonPathTooDeep,
	}
	for path, want := range cases {
		var got Reason
		if invalid := checkPath(path); invalid != nil {
			got = invalid.Reason
		}
		if got != want {
			t.Errorf("checkPath(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestParse_겹침과_대소문자(t *testing.T) {
	cases := []struct {
		name         string
		files, tests []string
		want         Reason
	}{
		{"files 와 tests 의 같은 경로는 덮어쓰기", []string{"test_a.py"}, []string{"test_a.py"}, ""},
		{"파일이자 폴더(files 와 tests 사이)", []string{"pkg"}, []string{"pkg/test_a.py"}, ReasonPathConflict},
		{"대소문자만 다른 폴더", []string{"Pkg/a.py"}, []string{"pkg/test_a.py"}, ReasonCaseConflict},
		{"같은 경로가 files 안에서 두 번", []string{"a.py", "a.py"}, nil, ReasonPathConflict},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, invalid := Parse(body(t, testCase.files, testCase.tests))
			var got Reason
			if invalid != nil {
				got = invalid.Reason
			}
			if got != testCase.want {
				t.Fatalf("reason = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestRejectedPaths_최상위_이름과_설정_파일(t *testing.T) {
	tests := []string{"conftest.py", "counted.py", "test_cost.py", "helpers/test_x.py"}
	files := []string{
		"counted.py",          // 테스트와 같은 경로 — 덮인다(거절 아님)
		"counted/__init__.py", // 테스트 보조 모듈을 가린다
		"helpers/other.py",    // 테스트 쪽 최상위 폴더 helpers 를 가린다
		"solution.py",         // 괜찮다
		"notes.txt",           // 모듈이 아니다
		"json.txt",            // 모듈이 아니다(.py 가 아닌 한 조각)
		"lib/conftest.py",     // 어느 깊이든
		"lib/evil.pth",        // 어느 깊이든
		"pytest/__init__.py",  // pytest 를 가린다
		"collections/x.py",    // 표준 라이브러리 패키지
		"lib/setup.cfg",       // 어느 깊이든
		"lib/json.py",         // 최상위가 아니다
	}
	parsed, invalid := Parse(body(t, files, tests))
	if invalid != nil {
		t.Fatal(invalid)
	}
	want := []string{"collections/x.py", "counted/__init__.py", "helpers/other.py", "lib/conftest.py", "lib/evil.pth", "lib/setup.cfg", "pytest/__init__.py"}
	if got := parsed.RejectedPaths(); !reflect.DeepEqual(got, want) {
		t.Fatalf("RejectedPaths = %v, want %v", got, want)
	}
	if got := parsed.OverwrittenPaths(); !reflect.DeepEqual(got, []string{"counted.py"}) {
		t.Fatalf("OverwrittenPaths = %v", got)
	}
}

func TestParse_시간_상한은_정수만(t *testing.T) {
	for _, raw := range []string{`1.5`, `"5"`, `0`, `301`, `null`} {
		encoded := `{"mode":"baseline","language":"python","time_limit_seconds":` + raw + `}`
		if _, invalid := Parse([]byte(encoded)); invalid == nil || invalid.Reason != ReasonBadTimeLimit {
			t.Errorf("time_limit_seconds=%s: %v, want bad_time_limit", raw, invalid)
		}
	}
	if _, invalid := Parse([]byte(`{"mode":"baseline","language":"python","time_limit_seconds":300}`)); invalid != nil {
		t.Errorf("300 을 받지 않았다: %v", invalid)
	}
}
