package verdict

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// 명세 §26 · §27 "결과 읽기": JUnit XML 의 <testcase> 는 어느 깊이에 있어도 읽는다(루트 바로 아래 · 중첩된 <testsuite>).
// 이 파일은 지금 있는 ParseJUnit(이름 = classname::name — Python 의 꼴)만 쓴다. Node 의 이름 꼴은 internal/languagecontract.

func namesOf(results []TestResult) []string {
	names := make([]string, 0, len(results))
	for _, result := range results {
		names = append(names, result.Name)
	}
	return names
}

// testdata/node-toplevel-nested.xml 은 node:test 의 JUnit 리포터가 실제로 낸 것(p7-probe · node 26):
// 최상위 테스트 둘(<testsuites> 바로 아래의 <testcase>)과 중첩 하나(<testsuite name="nested"> 안). 고치기 전에는 1개만 읽었다.
func TestParseJUnit_루트_바로_아래와_중첩된_묶음의_testcase를_모두_읽는다(t *testing.T) {
	document, err := os.ReadFile(filepath.Join("testdata", "node-toplevel-nested.xml"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseJUnit(document)
	if err != nil {
		t.Fatal(err)
	}
	names := namesOf(got)
	sort.Strings(names)
	want := []string{"nested::inner", "test::works", "test::works"}
	if strings.Join(names, "|") != strings.Join(want, "|") {
		t.Fatalf("읽은 이름 = %v, want %v (한 건도 빠지지 않아야 한다)", names, want)
	}
}

func TestParseJUnit_여러_단으로_중첩된_묶음도_읽는다(t *testing.T) {
	cases := []struct {
		name     string
		document string
		want     []string
	}{
		{"testsuites > testsuite > testsuite > testcase", `<testsuites><testsuite name="a"><testsuite name="b"><testsuite name="c">
<testcase classname="k" name="deep"/></testsuite></testsuite><testcase classname="k" name="shallow"/></testsuite></testsuites>`,
			[]string{"k::deep", "k::shallow"}},
		{"루트가 testsuite 이고 그 안에 중첩된 testsuite", `<testsuite name="root"><testcase classname="k" name="top"/>
<testsuite name="inner"><testcase classname="k" name="inner"/></testsuite></testsuite>`,
			[]string{"k::inner", "k::top"}},
		{"testsuites 바로 아래의 testcase 와 testsuite 의 testcase", `<testsuites><testcase classname="k" name="loose"/>
<testsuite name="s"><testcase classname="k" name="kept"/></testsuite></testsuites>`,
			[]string{"k::kept", "k::loose"}},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseJUnit([]byte(testCase.document))
			if err != nil {
				t.Fatal(err)
			}
			names := namesOf(got)
			sort.Strings(names)
			if strings.Join(names, "|") != strings.Join(testCase.want, "|") {
				t.Fatalf("읽은 이름 = %v, want %v", names, testCase.want)
			}
		})
	}
}

// 특성 시험(명세 §26 "Python 은 그대로" · 지시의 계약 4 "pytest 의 지금 결과는 읽은 것이 한 건도 달라지지 않는다"):
// testdata/pytest-*.xml 은 이미지 runner-python:test 의 고정 명령(python -P -m pytest -c /etc/runner/pytest.ini --rootdir=/work/src …)이
// blackbox/testdata 의 문제들로 실제로 낸 결과(2026-12-04)이고, *.golden 은 고치기 전의 ParseJUnit 이 읽은 (이름 · 결과)를 차례대로 적은 것이다.
// 결과 읽기를 바꾼 뒤에도 차례 · 이름 · 결과 · 판정이 그대로여야 한다.
func TestParseJUnit_pytest의_실제_결과는_고치기_전과_같게_읽는다(t *testing.T) {
	cases := []struct {
		file           string
		status, reason string
	}{
		{"pytest-mathutil", StatusPassed, ""},
		{"pytest-boundary", StatusPassed, ""},
		{"pytest-skip", StatusIncomplete, ReasonSkipped},
		{"pytest-xfail", StatusIncomplete, ReasonSkipped},
		{"pytest-teardown-fail", StatusFailed, ""}, // teardown 오류를 그 테스트의 error 로 합친 것(§16)까지 그대로
	}
	for _, testCase := range cases {
		t.Run(testCase.file, func(t *testing.T) {
			document, err := os.ReadFile(filepath.Join("testdata", testCase.file+".xml"))
			if err != nil {
				t.Fatal(err)
			}
			golden, err := os.ReadFile(filepath.Join("testdata", testCase.file+".golden"))
			if err != nil {
				t.Fatal(err)
			}
			got, err := ParseJUnit(document)
			if err != nil {
				t.Fatal(err)
			}
			var lines []string
			for _, result := range got {
				lines = append(lines, result.Name+"\t"+result.Outcome)
			}
			want := strings.Split(strings.TrimRight(string(golden), "\n"), "\n")
			if strings.Join(lines, "\n") != strings.Join(want, "\n") {
				t.Fatalf("읽은 것이 달라졌다:\n got %d줄:\n%s\nwant %d줄:\n%s", len(lines), strings.Join(lines, "\n"), len(want), strings.Join(want, "\n"))
			}
			if status, reason := Judge(got, nil); status != testCase.status || reason != testCase.reason {
				t.Fatalf("Judge = (%q, %q), want (%q, %q)", status, reason, testCase.status, testCase.reason)
			}
		})
	}
}
