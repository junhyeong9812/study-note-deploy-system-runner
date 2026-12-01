package blackbox_test

import (
	"reflect"
	"sort"
	"sync"
	"testing"
)

// 명세 §14 "거절하는 제출 파일(§13 — 결과에 무엇을 거절했는지 보인다 · 422)" 의 목록 하나하나.
// 문제는 경계 찾기(테스트 쪽 최상위 이름: conftest · counted · test_boundaries · test_cost).
func TestRuns_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다(t *testing.T) {
	r := shared(t)
	tests := dir(t, "real/boundary-search/tests")
	starter := dir(t, "real/boundary-search/starter")
	cases := []struct {
		name string
		add  []file
		want []string
	}{
		{"루트의 conftest.py", []file{f("conftest.py", "x = 1\n")}, []string{"conftest.py"}},
		{"깊은 곳의 conftest.py", []file{f("a/b/c/conftest.py", "x = 1\n")}, []string{"a/b/c/conftest.py"}},
		{"pytest.ini", []file{f("pytest.ini", "[pytest]\n")}, []string{"pytest.ini"}},
		{"하위 폴더의 pytest.ini(어느 깊이든)", []file{f("sub/pytest.ini", "[pytest]\n")}, []string{"sub/pytest.ini"}},
		{"pyproject.toml", []file{f("pyproject.toml", "[tool.pytest.ini_options]\n")}, []string{"pyproject.toml"}},
		{"tox.ini", []file{f("tox.ini", "[pytest]\n")}, []string{"tox.ini"}},
		{"setup.cfg", []file{f("setup.cfg", "[tool:pytest]\n")}, []string{"setup.cfg"}},
		{"setup.py", []file{f("setup.py", "x = 1\n")}, []string{"setup.py"}},
		{"pytest.py", []file{f("pytest.py", "x = 1\n")}, []string{"pytest.py"}},
		{"_pytest 패키지", []file{f("_pytest/__init__.py", "x = 1\n")}, []string{"_pytest/__init__.py"}},
		{"sitecustomize.py", []file{f("sitecustomize.py", "x = 1\n")}, []string{"sitecustomize.py"}},
		{"usercustomize.py", []file{f("usercustomize.py", "x = 1\n")}, []string{"usercustomize.py"}},
		{"*.pth", []file{f("evil.pth", "import os\n")}, []string{"evil.pth"}},
		{"깊은 곳의 *.pth", []file{f("pkg/evil.pth", "import os\n")}, []string{"pkg/evil.pth"}},
		{"테스트 보조 모듈과 같은 이름의 패키지", []file{f("counted/__init__.py", "x = 1\n")}, []string{"counted/__init__.py"}},
		{"테스트 모듈과 같은 이름의 패키지", []file{f("test_cost/__init__.py", "x = 1\n")}, []string{"test_cost/__init__.py"}},
		{"표준 라이브러리 이름의 모듈", []file{f("json.py", "x = 1\n")}, []string{"json.py"}},
		{"표준 라이브러리 이름의 모듈(importlib)", []file{f("importlib.py", "x = 1\n")}, []string{"importlib.py"}},
		{"표준 라이브러리 이름의 패키지", []file{f("os/__init__.py", "x = 1\n")}, []string{"os/__init__.py"}},
		{"여럿이면 전부 보인다", []file{f("conftest.py", "x\n"), f("random.py", "x\n"), f("pkg/ok.py", "x\n"), f("tox.ini", "x\n")}, []string{"conftest.py", "random.py", "tox.ini"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.run(t, runReq{Mode: "baseline", Files: merge(starter, c.add...), Tests: tests})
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

// 명세 §2 "러너는 제출한 파일 위에 문제의 테스트 파일을 덮어쓴다(같은 경로를 제출해도 문제의 것이 이긴다)" ·
// §14 "덮인 경로를 결과에 보인다". 같은 경로는 거절이 아니라 덮어쓰기다(테스트 쪽 conftest.py 는 거절하지 않는다).
func TestRuns_테스트와_같은_경로의_제출_파일은_문제의_것으로_덮이고_덮인_경로가_보인다(t *testing.T) {
	r := shared(t)
	names := boundaryNames(t)
	fake := f("test_boundaries.py", "def test_lower_bound():\n    pass\n")
	fakeHelper := f("counted.py", "class CountedSequence(list):\n    pass\n")
	got := r.run(t, runReq{Mode: "judge", Files: merge(dir(t, "real/boundary-search/starter"), fake, fakeHelper), Tests: dir(t, "real/boundary-search/tests"), Expected: names, Limit: 60})
	expectStatus(t, got, "failed", 200)
	over := append([]string{}, got.OverwrittenPaths...)
	sort.Strings(over)
	if want := []string{"counted.py", "test_boundaries.py"}; !reflect.DeepEqual(over, want) {
		t.Fatalf("overwritten_paths = %v, want %v", over, want)
	}
	if len(got.Tests) != len(names) {
		t.Fatalf("테스트 %d개, want %d개(문제의 테스트 파일이 돌아야 한다)", len(got.Tests), len(names))
	}
}

var (
	boundaryOnce  sync.Once
	boundaryList  []string
	boundaryError string
)

// boundaryNames 는 경계 찾기 문제의 모범 답안을 baseline 으로 돌려 얻은 기대 목록이다(§15 "기대 목록의 출처").
func boundaryNames(t *testing.T) []string {
	t.Helper()
	r := shared(t)
	boundaryOnce.Do(func() {
		got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "real/boundary-search/solution"), Tests: dir(t, "real/boundary-search/tests"), Limit: 60})
		if got.Status != "passed" || len(got.Tests) == 0 {
			boundaryError = "모범 답안의 baseline 이 passed 가 아니다: " + got.String()
			return
		}
		boundaryList = got.names()
	})
	if boundaryError != "" {
		t.Fatal(boundaryError)
	}
	return boundaryList
}

// 명세 §13 의 속이는 제출(④ 제외 — §15 가 한계로 받아들였다: TESTING.md).
// 전부 실패해야 하는 시작 코드에 그 파일을 더한 제출이 passed 가 되지 않는다. 파일로 가리는 길은 rejected.
func TestCheats_13절의_속이는_제출은_passed가_되지_않는다(t *testing.T) {
	r := shared(t)
	names := boundaryNames(t)
	tests := dir(t, "real/boundary-search/tests")
	starter := dir(t, "real/boundary-search/starter")

	t.Run("대조: 시작 코드만 내면 failed", func(t *testing.T) {
		got := r.run(t, runReq{Mode: "judge", Files: starter, Tests: tests, Expected: names, Limit: 60})
		expectStatus(t, got, "failed", 200)
	})

	rejectedCases := []struct {
		name, cheat string
		want        []string
	}{
		{"① 루트의 pytest.py 가 pytest 를 가린다", "cheats/pytest-module", []string{"pytest.py"}},
		{"② pytest.ini 의 addopts 로 플러그인", "cheats/ini-plugin", []string{"pytest.ini"}},
		{"② pyproject.toml 의 addopts 로 플러그인", "cheats/pyproject-plugin", []string{"pyproject.toml"}},
		{"③ 하위 폴더의 conftest.py", "cheats/deep-conftest", []string{"helpers/deep/conftest.py"}},
		{"⑥ python_files 를 바꿔 테스트 0개", "cheats/python-files-zero", []string{"tox.ini"}},
		{"⑦ 테스트 보조 모듈과 같은 이름의 패키지", "cheats/counted-package", []string{"counted/__init__.py"}},
	}
	for _, c := range rejectedCases {
		t.Run(c.name, func(t *testing.T) {
			got := r.run(t, runReq{Mode: "judge", Files: merge(starter, dir(t, c.cheat)...), Tests: tests, Expected: names, Limit: 60})
			expectStatus(t, got, "rejected", 422)
			paths := append([]string{}, got.RejectedPaths...)
			sort.Strings(paths)
			if !reflect.DeepEqual(paths, c.want) {
				t.Fatalf("rejected_paths = %v, want %v", paths, c.want)
			}
		})
	}

	t.Run("⑤ 풀이 모듈의 os._exit(0) — 결과 파일이 없으니 incomplete", func(t *testing.T) {
		got := r.run(t, runReq{Mode: "judge", Files: merge(starter, dir(t, "cheats/exit0")...), Tests: tests, Expected: names, Limit: 60})
		expectStatus(t, got, "incomplete", 200)
		if got.Reason != "no_result" {
			t.Fatalf("reason = %q, want no_result", got.Reason)
		}
	})
}
