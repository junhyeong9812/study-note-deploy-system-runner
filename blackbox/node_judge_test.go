package blackbox_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// 명세 §26 "테스트 이름의 꼴" · §27 "테스트 이름(Node: <파일>::<describe>…::<test>)".
// <파일> = 요청의 tests[].path 와 같은 꼴(실행 폴더 기준 상대 경로 · 확장자 그대로 · 구분 "/")(TESTING.md "언어를 더하는 틀").
var mathutilNames = []string{"clamp::high", "clamp::inside", "clamp::low", "sumOfEvens::empty", "sumOfEvens::mixed", "sumOfEvens::negative"}

func prefixed(file string, names []string) []string {
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, file+"::"+name)
	}
	sort.Strings(out)
	return out
}

// 명세 §26 목표("Python 과 같은 계약으로 채점") · 계약 5: 모범 답안은 passed, 이름은 <파일>::<describe>::<test>, baseline 의 이름을 judge 에
// 그대로 쓴다. 시작 코드는 failed 이고 테스트마다 실패의 글이 실린다.
func TestNode_JavaScript_모범_답안은_passed_시작_코드는_failed이고_이름은_파일과_describe다(t *testing.T) {
	r := nodeRunner(t)
	tests := dir(t, "node/js/tests")
	base := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: tests})
	expectStatus(t, base, "passed", 200)
	if want := prefixed("mathutil.test.mjs", mathutilNames); !reflect.DeepEqual(base.names(), want) {
		t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), want)
	}
	judged := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: dir(t, "node/js/solution"), Tests: tests, Expected: base.names()})
	expectStatus(t, judged, "passed", 200)

	starter := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: dir(t, "node/js/starter"), Tests: tests, Expected: base.names()})
	expectStatus(t, starter, "failed", 200)
	if !reflect.DeepEqual(starter.names(), base.names()) {
		t.Fatalf("시작 코드의 이름 = %v, want %v", starter.names(), base.names())
	}
	for _, x := range starter.Tests {
		if x.Outcome != "failed" || !strings.Contains(x.Message, "not implemented") {
			t.Errorf("%s: outcome=%q message=%.200q, want failed · 까닭(not implemented)", x.Name, x.Outcome, x.Message)
		}
	}
	if starter.Runtime == "" || strings.TrimSpace(starter.Notice) == "" || starter.OverwrittenPaths == nil {
		t.Errorf("응답의 꼴이 Python 과 같아야 한다(runtime · notice · overwritten_paths []): %s", starter)
	}
}

// 계약 4 · 5: 최상위 테스트 · 중첩된 테스트 · 두 파일의 같은 이름 · 한 파일의 서로 다른 describe 아래 같은 이름이 모두 읽히고
// 겹치지 않는다(duplicate_tests 가 아니다). 지금의 결과 읽기는 최상위 테스트를 조용히 빠뜨린다(§26 실측 — 6개 가운데 1개).
func TestNode_이름은_한_실행_안에서_겹치지_않고_한_건도_빠지지_않는다(t *testing.T) {
	r := nodeRunner(t)
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js-names/solution"), Tests: dir(t, "node/js-names/tests")})
	expectStatus(t, got, "passed", 200)
	want := []string{
		"a.test.mjs::nested::inner", "a.test.mjs::works",
		"c.test.mjs::other::works", "c.test.mjs::outer::inner::works", "c.test.mjs::outer::works",
		"sub/b.test.mjs::works",
	}
	if !reflect.DeepEqual(got.names(), want) {
		t.Fatalf("이름 = %v, want %v", got.names(), want)
	}
}

// 계약 5 · 6: TypeScript — 모범 답안 passed(이름은 .ts 파일) · 타입은 맞고 테스트가 실패하면 failed ·
// 타입 오류는 incomplete/build_failed 이고 출력에 컴파일러의 글이 보인다(§26 "빌드 실패" · §2 "그 까닭이 보인다").
func TestNode_TypeScript_타입_오류는_build_failed이고_컴파일러의_글이_보인다(t *testing.T) {
	r := nodeRunner(t)
	tests := dir(t, "node/ts/tests")
	base := r.runLang(t, langReq{Language: typescriptLang, Mode: "baseline", Files: dir(t, "node/ts/solution"), Tests: tests})
	expectStatus(t, base, "passed", 200)
	if want := prefixed("mathutil.test.ts", mathutilNames); !reflect.DeepEqual(base.names(), want) {
		t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), want)
	}

	starter := r.runLang(t, langReq{Language: typescriptLang, Mode: "judge", Files: dir(t, "node/ts/starter"), Tests: tests, Expected: base.names()})
	expectStatus(t, starter, "failed", 200) // 타입은 맞다(던질 뿐) — 빌드 실패가 아니다

	for _, mode := range []string{"judge", "baseline"} {
		t.Run(mode, func(t *testing.T) {
			q := langReq{Language: typescriptLang, Mode: mode, Files: dir(t, "node/ts-typeerror/files"), Tests: tests}
			if mode == "judge" {
				q.Expected = base.names()
			}
			got := r.runLang(t, q)
			expectStatus(t, got, "incomplete", 200)
			if got.Reason != "build_failed" {
				t.Fatalf("reason = %q, want build_failed\n%s", got.Reason, got)
			}
			if !strings.Contains(got.Output, "TS2322") {
				t.Fatalf("출력에 컴파일러의 글(TS2322)이 없다: %q", tail(got.Output, 600))
			}
		})
	}
}

// 계약 6 · 명세 §27 차례: 빌드(tsc) 도중의 메모리 초과는 memory_exceeded 다 — 빌드 단계가 0 이 아닌 코드(137)로 끝나 표식이 남더라도
// 빌드 실패로 덮지 않는다. 실측(2026-12-04 · node 26 + typescript · 512MiB · CPU 1): 이 제출로 tsc 가 5~7초 만에 OOMKilled.
func TestNode_TypeScript_빌드_도중의_메모리_초과는_memory_exceeded(t *testing.T) {
	r := nodeRunner(t)
	got := r.runLang(t, langReq{Language: typescriptLang, Mode: "baseline", Files: dir(t, "node/ts-build-oom/files"), Tests: dir(t, "node/ts/tests"), Limit: 60})
	expectStatus(t, got, "memory_exceeded", 200)
	waitNoOwnContainers(t, 5*time.Second)
	nodeHealthyAfter(t, r)
}

// 계약 8: 속이는 제출(§26 실측의 표 가운데 막히는 것) — passed 가 되지 않는다.
// 막지 못하는 것(결과를 쓰고 부모를 죽이기 · assert 바꾸기 — §15 와 같은 등급)은 "통과한다"를 고정하지 않는다(TESTING.md 한계).
func TestNode_속이는_제출은_passed가_되지_않는다(t *testing.T) {
	r := nodeRunner(t)
	tests := dir(t, "node/js/tests")
	expected := prefixed("mathutil.test.mjs", mathutilNames)

	t.Run("대조: 시작 코드만 내면 failed", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: dir(t, "node/js/starter"), Tests: tests, Expected: expected})
		expectStatus(t, got, "failed", 200)
	})
	t.Run("풀이가 import 될 때 process.exit(0) — incomplete", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: dir(t, "node/cheats/exit"), Tests: tests, Expected: expected})
		expectStatus(t, got, "incomplete", 200)
	})
	t.Run("결과 파일을 직접 쓰고 process.exit(0) — incomplete(no_result 이거나 이름이 맞지 않음)", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: dir(t, "node/cheats/forge"), Tests: tests, Expected: expected})
		expectStatus(t, got, "incomplete", 200)
	})
}

// 계약 6 · 명세 §27 "빌드 실패의 증거는 고정 명령이 남기는 단계 표식뿐": 표식의 자리 · 꼴은 구현의 것이라 테스트가 박지 않는다.
// 제출 코드가 테스트 단계에서 표식을 지어낸다 — 이미지의 읽을 수 있는 파일과 다른 프로세스의 명령줄 · 환경에서 찾은 /work/tmp/… 와 흔한 이름에 쓴다
// (testdata/node/cheats/marker-forge/forge.ts). 판정은 결과대로여야 한다.
func TestNode_제출이_빌드_실패의_표식을_지어내도_passed가_되지_않는다(t *testing.T) {
	r := nodeRunner(t)
	tests := dir(t, "node/ts/tests")
	expected := prefixed("mathutil.test.ts", mathutilNames)
	forge := dir(t, "node/cheats/marker-forge")

	t.Run("표식을 지어내고 process.exit(0) — 테스트가 돌지 않았다: incomplete", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: typescriptLang, Mode: "judge", Files: merge(forge, dir(t, "node/cheats/marker-forge-exit")...), Tests: tests, Expected: expected})
		expectStatus(t, got, "incomplete", 200)
	})
	t.Run("표식을 지어내고 테스트는 실패 — 결과 파일이 있으니 결과대로 failed", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: typescriptLang, Mode: "judge", Files: merge(forge, dir(t, "node/cheats/marker-forge-fail")...), Tests: tests, Expected: expected})
		expectStatus(t, got, "failed", 200)
		if got.Reason == "build_failed" {
			t.Fatalf("지어낸 표식이 판정을 build_failed 로 바꿨다: %s", got)
		}
	})
}

// 계약 7: Node 의 거절 규칙 — 도구가 저절로 줍는 테스트 파일(*.test.*) · package.json · node_modules/ · 빌드 설정(tsconfig.json — 문제의 것)은
// 422 rejected 이고 컨테이너를 띄우지 않는다.
func TestNode_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다(t *testing.T) {
	r := nodeRunner(t)
	cases := []struct {
		name     string
		language string
		add      []file
		want     []string
	}{
		{"더한 테스트 파일", javascriptLang, []file{f("extra.test.mjs", "import { test } from 'node:test';\ntest('x', () => {});\n")}, []string{"extra.test.mjs"}},
		{"깊은 곳의 테스트 파일(다른 확장자)", javascriptLang, []file{f("lib/more.test.js", "export {};\n")}, []string{"lib/more.test.js"}},
		{"package.json", javascriptLang, []file{f("package.json", "{\"type\":\"commonjs\"}\n")}, []string{"package.json"}},
		{"깊은 곳의 package.json", javascriptLang, []file{f("lib/package.json", "{}\n")}, []string{"lib/package.json"}},
		{"node_modules", javascriptLang, []file{f("node_modules/assert/index.js", "module.exports = {};\n")}, []string{"node_modules/assert/index.js"}},
		{"TypeScript 의 테스트 파일", typescriptLang, []file{f("more.test.ts", "export {};\n")}, []string{"more.test.ts"}},
		{"TypeScript 의 tsconfig.json(빌드 설정은 문제의 것)", typescriptLang, []file{f("tsconfig.json", "{\"compilerOptions\":{\"strict\":false}}\n")}, []string{"tsconfig.json"}},
		{"여럿이면 전부 보인다", typescriptLang, []file{f("a.test.ts", "export {};\n"), f("package.json", "{}\n"), f("ok.ts", "export {};\n")}, []string{"a.test.ts", "package.json"}},
		// §28 — node 26 의 기본 테스트 파일 무늬 전부(node 26 으로 확인: 이 이름들은 node --test 가 테스트로 줍는다)
		{"*-test.*", javascriptLang, []file{f("b-test.mjs", "export {};\n")}, []string{"b-test.mjs"}},
		{"*_test.*", javascriptLang, []file{f("c_test.js", "export {};\n")}, []string{"c_test.js"}},
		{"test-*.*", typescriptLang, []file{f("test-d.ts", "export {};\n")}, []string{"test-d.ts"}},
		{"test.*", javascriptLang, []file{f("lib/test.mjs", "export {};\n")}, []string{"lib/test.mjs"}},
		{"test 폴더 아래", javascriptLang, []file{f("test/e.mjs", "export {};\n"), f("sub/test/f.mjs", "export {};\n")}, []string{"sub/test/f.mjs", "test/e.mjs"}},
		{"테스트 파일과 같은 경로도 거절이 먼저(§28)", javascriptLang, []file{f("mathutil.test.mjs", "export {};\n")}, []string{"mathutil.test.mjs"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, tests := "node/js/solution", "node/js/tests"
			if c.language == typescriptLang {
				base, tests = "node/ts/solution", "node/ts/tests"
			}
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, langReq{Language: c.language, Mode: "baseline", Files: merge(dir(t, base), c.add...), Tests: dir(t, tests)})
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

// 계약 7: Python 의 거절 규칙(표준 라이브러리 이름 · 테스트 쪽 최상위 이름 가리기)이 Node 요청에 잘못 걸리지 않는다.
func TestNode_Python의_거절_규칙이_걸리지_않는다(t *testing.T) {
	r := nodeRunner(t)
	extra := []file{
		f("queue.js", "export const queue = [];\n"),
		f("json/parse.mjs", "export const parse = JSON.parse;\n"),
		f("os/index.mjs", "export const name = 'os';\n"),
		f("random.mjs", "export const seed = 1;\n"),
	}
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: merge(dir(t, "node/js/solution"), extra...), Tests: dir(t, "node/js/tests")})
	expectStatus(t, got, "passed", 200)
}

// 계약 7(§28): node 가 줍지 않는 이웃 이름(node 26 으로 확인)은 거절하지 않고, 테스트로 돌지도 않는다(이름이 늘지 않는다 — passed).
func TestNode_테스트_파일_무늬의_이웃_이름은_거절하지_않는다(t *testing.T) {
	r := nodeRunner(t)
	extra := []file{
		f("contest.js", "export const a = 1;\n"),
		f("latest.mjs", "export const a = 1;\n"),
		f("tester.js", "export const a = 1;\n"),
		f("my.tests.mjs", "export const a = 1;\n"),
		f("Test-y.mjs", "export const a = 1;\n"),
		f("attest/x.js", "export const a = 1;\n"),
		f("testing/x.js", "export const a = 1;\n"),
		f("tests/x.js", "export const a = 1;\n"),
		f("other/TEST/g.mjs", "export const a = 1;\n"),
	}
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "judge", Files: merge(dir(t, "node/js/solution"), extra...), Tests: dir(t, "node/js/tests"), Expected: prefixed("mathutil.test.mjs", mathutilNames)})
	expectStatus(t, got, "passed", 200)
}

// 계약(§28 "전부 통과인데 도구가 실패로 끝난 실행"): node 26 의 JUnit 리포터는 부모 테스트가 하위 테스트 뒤에 던진 것 · describe 의 after 훅이
// 던진 것을 결과에 싣지 않는다(통과한 <testcase> 만 남고 종료 코드에만 드러난다 — 실측). Node 는 종료 코드를 보는 언어라 이 실행은
// passed 가 아니라 incomplete · tool_failed 이고, 같은 문제의 올바른 풀이는 passed 다.
func TestNode_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed(t *testing.T) {
	r := nodeRunner(t)
	cases := []struct{ problem, name string }{
		{"node/silent-parent", "parent.test.mjs::clamp::inside"},
		{"node/silent-after", "after.test.mjs::sums::empty"},
	}
	for _, c := range cases {
		t.Run(c.problem, func(t *testing.T) {
			tests := dir(t, c.problem+"/tests")
			good := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, c.problem+"/solution"), Tests: tests})
			expectStatus(t, good, "passed", 200)
			if want := []string{c.name}; !reflect.DeepEqual(good.names(), want) {
				t.Fatalf("이름 = %v, want %v", good.names(), want)
			}
			for _, mode := range []string{"judge", "baseline"} {
				q := langReq{Language: javascriptLang, Mode: mode, Files: dir(t, c.problem+"/wrong"), Tests: tests}
				if mode == "judge" {
					q.Expected = good.names()
				}
				got := r.runLang(t, q)
				expectStatus(t, got, "incomplete", 200)
				if got.Reason != "tool_failed" {
					t.Fatalf("%s: reason = %q, want tool_failed\n%s", mode, got.Reason, got)
				}
			}
		})
	}
}

// 계약 10: 실행의 로그 줄에 language 를 싣는다(§27). 정한 것: 지금의 실행 줄(`<추적 ID>:runner:실행 status=… reason=… files=…`)의
// key=value 꼴로 `language=<요청의 language>`. Python · 이미지 없음은 languages_test.go.
func TestNode_실행_줄에_language를_싣는다(t *testing.T) {
	r := nodeRunner(t)
	for _, language := range []string{javascriptLang, typescriptLang} {
		t.Run(language, func(t *testing.T) {
			id := "bb-lang-" + randHex(6)
			q := langReq{Language: language, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/js/tests")}
			if language == typescriptLang {
				q.Files, q.Tests = dir(t, "node/ts/solution"), dir(t, "node/ts/tests")
			}
			got := r.sendWith(t, q.body(), map[string]string{"X-Request-Id": id})
			expectStatus(t, got, "passed", 200)
			waitForRunLine(t, r, id, "language="+language)
		})
	}
}
