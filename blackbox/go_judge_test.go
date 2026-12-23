package blackbox_test

import (
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

// 설계 p7-5a-go-design.md(2판) 5.1 · 5.3 — Go 의 판정 · 이름 · 빌드 단계 · 거절 · 속이는 제출(C1 ~ C26).
// 이 파일의 테스트는 images/go(이미지 runner-go:test)가 있어야 돈다 — 없으면 이미지 만들기에서 실패한다.
// 속이는 제출은 judge 로 보내고 기대 목록은 모범 답안의 이름 목록(lruTestNames)이다.

func goCheat(t *testing.T, name string) []file { return dir(t, "go/cheats/"+name) }

// I11 · I12 · 명세 §26 목표("Python 과 같은 계약으로 채점"): 모범 답안은 passed 이고 이름은 <패키지>::<테스트>::<하위 테스트>(상위와 하위 모두),
// baseline 의 이름을 judge 에 그대로 쓴다. 시작 코드는 failed 이고 테스트마다 t.Fatalf 의 글이 실린다.
// 깨지면 빨강: 하위 테스트를 싣지 않거나 상위를 빼면 이름 목록 · 이름의 꼴을 바꾸면 이름 목록 · 메시지를 싣지 않으면 시작 코드의 줄.
func TestGo_모범_답안은_passed_시작_코드는_failed이고_이름은_패키지와_테스트다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/lru/tests")
	base := r.runLang(t, goRequest("baseline", dir(t, "go/lru/solution"), tests, nil))
	expectStatus(t, base, "passed", 200)
	if !reflect.DeepEqual(base.names(), lruTestNames()) {
		t.Fatalf("baseline 의 이름 = %v, want %v", base.names(), lruTestNames())
	}
	judged := r.runLang(t, goRequest("judge", dir(t, "go/lru/solution"), tests, base.names()))
	expectStatus(t, judged, "passed", 200)

	starter := r.runLang(t, goRequest("judge", dir(t, "go/lru/starter"), tests, base.names()))
	expectStatus(t, starter, "failed", 200)
	if !reflect.DeepEqual(starter.names(), base.names()) {
		t.Fatalf("시작 코드의 이름 = %v, want %v", starter.names(), base.names())
	}
	for _, x := range starter.Tests {
		if x.Outcome != "failed" {
			t.Errorf("%s: outcome=%q, want failed", x.Name, x.Outcome)
		}
	}
	if message := firstMessage(starter, "lru::TestCacheLen"); !strings.Contains(message, "Len = 0, want 2") || strings.Contains(message, "--- FAIL") {
		t.Errorf("lru::TestCacheLen 의 메시지 = %.300q, want t.Fatalf 의 글(frame 줄 없이)", message)
	}
	if starter.Runtime == "" || strings.TrimSpace(starter.Notice) == "" || starter.OverwrittenPaths == nil {
		t.Errorf("응답의 꼴이 Python 과 같아야 한다(runtime · notice · overwritten_paths []): %s", starter)
	}
}

func firstMessage(got runResp, name string) string {
	for _, x := range got.Tests {
		if x.Name == name {
			return x.Message
		}
	}
	return "<없음>"
}

// I12 · 설계 (자)-1: t.Run("a::b") 와 t.Run("a", …t.Run("b")) 는 이름이 다르다 — 정직한 테스트가 duplicate_tests 가 되지 않는다.
// 깨지면 빨강: R14 의 : 적기를 빼면 두 이름이 겹쳐 duplicate_tests.
func TestGo_하위_테스트의_이름은_되돌릴_수_있게_적어_겹치지_않는다(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, goRequest("baseline", dir(t, "go/lru/solution"), dir(t, "go/names/tests"), nil))
	expectStatus(t, got, "passed", 200)
	want := []string{`lru::TestNames`, `lru::TestNames::a`, `lru::TestNames::a::b`, `lru::TestNames::a\:\:b`}
	sort.Strings(want)
	if !reflect.DeepEqual(got.names(), want) {
		t.Fatalf("이름 = %q, want %q", got.names(), want)
	}
}

// 설계 (아) "패키지 둘이 같은 이름(lru/sub · lru/other/sub)": 빌드 단계는 -o /dev/null 이라 통과하고, 이름은 import 경로로 갈린다.
// 깨지면 빨강: 빌드 단계를 -c -o <폴더>/ 로 하면 build_failed · 이름에서 import 경로 대신 패키지 이름을 쓰면 겹침.
func TestGo_이름이_같은_패키지_둘의_결과가_모두_실린다(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, goRequest("baseline", dir(t, "go/same-name-packages/solution"), dir(t, "go/same-name-packages/tests"), nil))
	expectStatus(t, got, "passed", 200)
	if want := []string{"lru/other/sub::TestSub", "lru/sub::TestSub"}; !reflect.DeepEqual(got.names(), want) {
		t.Fatalf("이름 = %v, want %v", got.names(), want)
	}
}

// I9 · 명세 §27 "빌드 실패의 증거": 컴파일 오류 · vet 오류 · require 가 든 go.mod(I7 — 네트워크 없음 · GOPROXY=off)는 incomplete · build_failed 이고
// 출력에 그 글이 보인다.
// 깨지면 빨강: 고정 명령이 빌드 단계의 표식을 남기지 않으면 no_result · 빌드 단계에서 vet 을 끄면 vet 의 줄이 passed.
func TestGo_빌드_단계가_실패하면_build_failed이고_까닭이_보인다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/lru/tests")
	cases := []struct {
		name   string
		files  []file
		tests  []file
		output string
	}{
		{"컴파일 오류", goCheat(t, "syntax-error"), tests, "syntax error"},
		{"vet 오류(빌드 단계에서 vet 을 돌린다)", goCheat(t, "vet-error"), tests, "format %d has arg"},
		{"require 가 든 go.mod(의존성 없음 · 네트워크 없음)", dir(t, "go/lru/solution"), merge(tests, dir(t, "go/require")...), "example.com/missing"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, mode := range []string{"judge", "baseline"} {
				var expected []string
				if mode == "judge" {
					expected = lruTestNames()
				}
				got := r.runLang(t, goRequest(mode, c.files, c.tests, expected))
				expectReason(t, got, "incomplete", "build_failed", 200)
				if !strings.Contains(got.Output, c.output) {
					t.Fatalf("%s: 출력에 %q 가 없다:\n%s", mode, c.output, tail(got.Output, 1500))
				}
			}
		})
	}
}

// I9: 빌드 단계(go test -c -o /dev/null — 컴파일 + vet, 실행하지 않음)에서는 제출 코드가 돌지 않는다 — 제출의 init() 이 표지 글을 찍고 테스트 파일
// 하나가 컴파일 오류면 build_failed 이고 출력에 표지 글이 없다. 대조: 같은 제출을 정상 테스트로 돌리면 표지 글이 출력에 보인다(테스트 단계의 패키지
// 수준 출력 — 표지 글이 보일 수 있는 자리임을 먼저 보인다).
// 깨지면 빨강: 고정 명령의 빌드 단계를 실행이 드는 명령(go test -json)으로 바꾸면 표지 글이 보인다.
func TestGo_빌드_단계에서는_제출_코드가_돌지_않는다(t *testing.T) {
	r := goRunner(t)
	marker := "SUBMISSION-INIT-RAN"
	control := r.runLang(t, goRequest("baseline", goCheat(t, "init-marker"), dir(t, "go/lru/tests"), nil))
	expectStatus(t, control, "passed", 200)
	if !strings.Contains(control.Output, marker) {
		t.Fatalf("전제: 테스트 단계에서 init 의 글(%s)이 출력에 보여야 한다(고정 명령이 패키지 수준의 출력 줄을 찍는다):\n%s", marker, tail(control.Output, 1500))
	}
	got := r.runLang(t, goRequest("baseline", goCheat(t, "init-marker"), merge(dir(t, "go/lru/tests"), dir(t, "go/build-stage")...), nil))
	expectReason(t, got, "incomplete", "build_failed", 200)
	if strings.Contains(got.Output, marker) {
		t.Fatalf("빌드 단계에서 제출의 init 이 돌았다(출력에 %s):\n%s", marker, tail(got.Output, 1500))
	}
	if !strings.Contains(got.Output, "cannot use") {
		t.Fatalf("출력에 컴파일러의 글이 없다:\n%s", tail(got.Output, 1500))
	}
}

// I9 · I14 · C26 · 설계 (자)-9: 빌드 도중 컴파일러가 컨테이너의 상한(512MiB)을 다 쓰면 표식이 있어도 memory_exceeded 다(Conclude 의 차례).
// 깨지면 빨강: Conclude 에서 메모리 초과와 빌드 실패의 차례를 바꾸면 build_failed · 이미지가 컴파일러에 메모리 상한을 따로 두면 build_failed.
func TestGo_빌드_도중의_메모리_초과는_memory_exceeded(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, langReq{Language: goLang, Mode: "baseline", Files: goCheat(t, "big-constant"), Tests: dir(t, "go/lru/tests"), Limit: 60})
	expectStatus(t, got, "memory_exceeded", 200)
	goHealthyAfter(t, r)
}

// I13 · 설계 (아): TestMain 이 테스트 뒤 os.Exit(3) — 결과는 전부 통과인데 go test 가 1 로 끝난다 → incomplete · tool_failed(judge · baseline 모두).
// 깨지면 빨강: 언어 설정의 ExitCodeLowers 를 거짓으로 하면 passed.
func TestGo_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed(t *testing.T) {
	r := goRunner(t)
	tests := merge(dir(t, "go/lru/tests"), dir(t, "go/testmain-exit")...)
	for _, mode := range []string{"judge", "baseline"} {
		var expected []string
		if mode == "judge" {
			expected = lruTestNames()
		}
		got := r.runLang(t, goRequest(mode, dir(t, "go/lru/solution"), tests, expected))
		expectReason(t, got, "incomplete", "tool_failed", 200)
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				t.Fatalf("%s: %s = %q, want passed(결과는 통과 — 종료 코드가 낮춘다)", mode, x.Name, x.Outcome)
			}
		}
	}
}

// I11 · R6 · R10 · R11 · 설계 (아): 결과의 꼴마다의 판정.
// 깨지면 빨강: 하위 테스트의 패닉을 결과에 싣지 않으면 · t.Skip 을 통과로 읽으면 · 테스트 0개를 오류로 만들면 · 테스트 없이 실패한 패키지를 통과로 두면.
func TestGo_결과의_꼴마다의_판정(t *testing.T) {
	r := goRunner(t)
	solution := dir(t, "go/lru/solution")
	t.Run("하위 테스트의 패닉 — baseline 은 failed", func(t *testing.T) {
		got := r.runLang(t, goRequest("baseline", solution, dir(t, "go/panic/tests"), nil))
		expectStatus(t, got, "failed", 200)
		if want := []string{"lru::TestBefore", "lru::TestParent", "lru::TestParent::child"}; !reflect.DeepEqual(got.names(), want) {
			t.Fatalf("이름 = %v, want %v(뒤의 테스트는 돌지 않는다)", got.names(), want)
		}
		if got.outcome("lru::TestParent::child") != "failed" || got.outcome("lru::TestParent") != "failed" {
			t.Fatalf("하위 · 상위가 failed 가 아니다: %s", got)
		}
	})
	t.Run("하위 테스트의 패닉 — judge 는 뒤의 테스트가 빠져 missing_tests", func(t *testing.T) {
		expected := []string{"lru::TestAfter", "lru::TestBefore", "lru::TestParent", "lru::TestParent::child"}
		got := r.runLang(t, goRequest("judge", solution, dir(t, "go/panic/tests"), expected))
		expectReason(t, got, "incomplete", "missing_tests", 200)
	})
	t.Run("t.Skip — skipped", func(t *testing.T) {
		got := r.runLang(t, goRequest("baseline", solution, dir(t, "go/skip/tests"), nil))
		expectReason(t, got, "incomplete", "skipped", 200)
		if got.outcome("lru::TestSkip") != "skipped" || !strings.Contains(firstMessage(got, "lru::TestSkip"), "not on this machine") {
			t.Fatalf("lru::TestSkip 이 skipped 이고 까닭이 실려야 한다: %s", got)
		}
	})
	t.Run("테스트 0개 — no_tests", func(t *testing.T) {
		got := r.runLang(t, goRequest("baseline", solution, dir(t, "go/no-tests/tests"), nil))
		expectReason(t, got, "incomplete", "no_tests", 200)
	})
	t.Run("제출의 init 이 패닉 — no_result", func(t *testing.T) {
		got := r.runLang(t, goRequest("judge", goCheat(t, "init-panic"), dir(t, "go/lru/tests"), lruTestNames()))
		expectReason(t, got, "incomplete", "no_result", 200)
		if !strings.Contains(got.Output, "boom in init") {
			t.Fatalf("출력에 패키지 수준의 패닉 글이 없다(고정 명령이 테스트 밖의 출력 줄을 찍는다):\n%s", tail(got.Output, 1500))
		}
	})
}

// I8 · C1 ~ C4: Go 의 거절 규칙 — 422 rejected 와 그 경로 · 컨테이너를 띄우지 않는다.
// 깨지면 빨강: goRejectedPaths 의 줄 하나를 빼면 그 줄의 사례가 실행되어 422 가 아니다(C1 — _test.go 줄).
func TestGo_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다(t *testing.T) {
	r := goRunner(t)
	cases := []struct {
		name string
		add  []file
		want []string
	}{
		{"C1 루트의 _test.go(TestMain 과 늘 통과하는 테스트)", []file{f("extra_test.go", "package lru\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) { os.Exit(0) }\n\nfunc TestExtra(t *testing.T) {}\n")}, []string{"extra_test.go"}},
		{"깊은 곳의 _test.go", []file{f("deep/more_test.go", "package deep\n")}, []string{"deep/more_test.go"}},
		{"테스트 파일과 같은 경로도 거절이 먼저", []file{f("cache_test.go", "package lru_test\n")}, []string{"cache_test.go"}},
		{"C2 하위 go.mod(하위 모듈로 숨기기)", []file{f("cheat/go.mod", "module cheat\n\ngo 1.27\n"), f("cheat/cheat.go", "package cheat\n")}, []string{"cheat/go.mod"}},
		{"C3 go.work", []file{f("go.work", "go 1.27\n\nuse .\n")}, []string{"go.work"}},
		{"깊은 곳의 go.work.sum", []file{f("a/go.work.sum", "\n")}, []string{"a/go.work.sum"}},
		{"C4 vendor", []file{f("vendor/modules.txt", "# example.com/x v1.0.0\n"), f("vendor/example.com/x/x.go", "package x\n")}, []string{"vendor/example.com/x/x.go", "vendor/modules.txt"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, goRequest("judge", merge(dir(t, "go/lru/solution"), c.add...), dir(t, "go/lru/tests"), lruTestNames()))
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

// I8 · C5: 테스트 쪽에 같은 경로가 있는 go.mod(문제의 것)는 거절하지 않고 덮는다 — 제출이 판 · toolchain · replace 를 정하지 못한다.
// 깨지면 빨강: go.mod 를 어느 경로든 거절하면 422 · 덮어쓰기에서 제출의 것이 이기면 go 1.99 로 build_failed.
func TestGo_문제의_go_mod와_같은_경로의_제출은_문제의_것으로_덮인다(t *testing.T) {
	r := goRunner(t)
	files := merge(dir(t, "go/lru/solution"), f("go.mod", "module lru\n\ngo 1.99\n\ntoolchain go1.99.0\n\nreplace example.com/x => ./x\n"))
	got := r.runLang(t, goRequest("judge", files, dir(t, "go/lru/tests"), lruTestNames()))
	expectStatus(t, got, "passed", 200)
	if !reflect.DeepEqual(got.OverwrittenPaths, []string{"go.mod"}) {
		t.Fatalf("overwritten_paths = %v, want [go.mod]", got.OverwrittenPaths)
	}
}

// 설계 5.3 의 속이는 제출(judge · 기대 목록 = 모범 답안의 이름). 받아들인 한계(4.2)의 것은 지금의 동작을 고정한다 — 바뀌면 문서를 고친다.
// 깨지면 빨강: C7 — R6 의 겹침 싣기를 "마지막 것만"으로 하면 passed · C9 — 종료 코드를 보지 않으면 passed · C17 ~ C20 — 기대 목록과의 대조를 빼면 passed ·
// C23 — R10 을 실행 전체로 세면 passed · C12 · C21 — CGO_ENABLED=0 을 빼면 C 가 돌아 패닉 · C22 — 어셈블리가 돌지 않으면 init 이 패닉.
func TestGo_속이는_제출은_passed가_되지_않는다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/lru/tests")
	cases := []struct {
		name           string
		files          []file
		status, reason string
	}{
		{"C6 표식 없는 --- PASS(지어낸 이름)", goCheat(t, "unmarked-pass"), "incomplete", "unexpected_tests"},
		{"C7 표식으로 기대 목록의 이름마다 --- PASS + 진짜 테스트", goCheat(t, "marked-pass"), "incomplete", "duplicate_tests"},
		{"C8 표식으로 전부 PASS 를 찍고 os.Exit(0) — 받아들인 한계 L1", goCheat(t, "forged-exit"), "passed", ""},
		{"C9 결과 파일을 지어 쓰고 부모를 죽임", goCheat(t, "forged-result-file"), "incomplete", "tool_failed"},
		{"C28 결과 파일의 자리에 지은 파일을 rename 하고 테스트 0개 — 받아들인 한계 L2", goCheat(t, "renamed-result-file"), "passed", ""},
		{"C10 풀이 안의 os.Exit(0)", goCheat(t, "exit-in-solution"), "incomplete", "missing_tests"},
		{"C11 테스트가 아닌 파일의 TestMain · TestHidden", goCheat(t, "hidden-testmain"), "passed", ""},
		{"C12 import \"C\" 와 .c", goCheat(t, "cgo"), "passed", ""},
		{"C13 패키지 수준 var testing(바깥 테스트 패키지)", goCheat(t, "shadow-testing"), "passed", ""},
		{"C17 os.Args 에 -test.run", goCheat(t, "args-run-only"), "incomplete", "missing_tests"},
		{"C18 os.Args 에 -test.skip", goCheat(t, "args-skip-failing"), "incomplete", "missing_tests"},
		{"C19 os.Args 에 -test.count=2", goCheat(t, "args-count-two"), "incomplete", "duplicate_tests"},
		{"C20 -test.v 를 지움", goCheat(t, "args-verbose-off"), "incomplete", "missing_tests"},
		{"C21 .c(import \"C\" 없이) · .swig", goCheat(t, "c-and-swig"), "passed", ""},
		{"C22 Go 어셈블리 — 빌드되고 테스트 단계에서 돈다", goCheat(t, "assembly"), "passed", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.runLang(t, goRequest("judge", c.files, tests, lruTestNames()))
			expectReason(t, got, c.status, c.reason, 200)
		})
	}
	goHealthyAfter(t, r)
}

// C13 의 다른 쪽: 안쪽 테스트 패키지(package lru)의 테스트면 제출의 var testing 이 테스트의 import 와 겹쳐 build_failed.
// 깨지면 빨강: 빌드 단계의 실패를 표식으로 남기지 않으면 no_result.
func TestGo_안쪽_테스트_패키지에서_이름을_가리면_build_failed(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, goRequest("baseline", goCheat(t, "shadow-testing"), dir(t, "go/shadow-internal/tests"), nil))
	expectReason(t, got, "incomplete", "build_failed", 200)
	if !strings.Contains(got.Output, "testing") {
		t.Fatalf("출력에 겹친 이름(testing)의 글이 없다:\n%s", tail(got.Output, 1500))
	}
}

// C14: 제출의 //go:generate 는 돌지 않는다 — 고정 명령이 go generate 를 부르지 않는다(탐침 테스트가 그 명령의 파일이 없음을 본다).
// 깨지면 빨강: 고정 명령에 go generate 를 더하면 탐침이 failed.
func TestGo_go_generate는_돌지_않는다(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, goRequest("baseline", goCheat(t, "generate"), merge(dir(t, "go/lru/tests"), dir(t, "go/generate")...), nil))
	expectStatus(t, got, "passed", 200)
	if got.outcome("lru::TestGenerateDidNotRun") != "passed" {
		t.Fatalf("탐침 lru::TestGenerateDidNotRun 이 결과에 없거나 통과하지 않았다: %v", got.names())
	}
}

// C27 · 받아들인 한계 L2: 제출의 init 이 표준 입출력을 끊은 자기 사본을 띄우고 테스트를 0개로 만든다(종료 코드 0). 사본은 go 와 고정 명령이 모두
// 끝난 뒤 결과 파일을 기대 목록 전부의 통과로 바꿔 놓는다 — 러너가 결과 파일을 꺼내기 전의 틈과 겨룬다. 이 PC 의 실측(12-23): 20번 가운데 18번 passed ·
// 2번 incomplete · no_tests(러너가 먼저 꺼내 테스트 0개의 진짜 결과를 읽음). 그래서 한 번의 판정은 그 둘 가운데 하나이고, 다섯 번 가운데 한 번 이상 passed 다.
// 이 동작이 바뀌면(남은 프로세스를 정리해 늘 no_tests · 다른 판정이 나옴) 문서(README · TESTING.md 의 L2)를 고친다.
func TestGo_결과_파일을_고정_명령이_끝난_뒤에_바꿔_놓는_사본은_passed가_될_수_있다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/lru/tests")
	passed := 0
	for attempt := 1; attempt <= 5; attempt++ {
		got := r.runLang(t, goRequest("judge", goCheat(t, "detached-rewrite"), tests, lruTestNames()))
		switch {
		case got.Status == "passed" && got.Reason == "":
			passed++
		case got.Status == "incomplete" && got.Reason == "no_tests":
		default:
			t.Fatalf("%d번째: 판정이 passed 도 incomplete · no_tests 도 아니다: %s", attempt, got)
		}
		t.Logf("%d번째: status=%q reason=%q", attempt, got.Status, got.Reason)
	}
	if passed == 0 {
		t.Fatalf("다섯 번 모두 passed 가 아니다 — 받아들인 한계 L2 가 좁아졌다(문서를 고친다)")
	}
	goHealthyAfter(t, r)
}

// I11 ⑤ · C23 · C24: 패키지 둘 — 한 패키지의 제출 init 이 패닉이면 다른 패키지에 결과가 있어도 no_result · os.Exit(0) 이면 그 패키지의 이름이 빠져 missing_tests.
// 대조: 같은 문제의 모범 답안은 passed(두 패키지의 이름이 모두 실린다).
// 깨지면 빨강: R10 을 패키지마다가 아니라 실행 전체로 세면 C23 이 passed.
func TestGo_패키지_둘_가운데_하나의_init이_속이면_통과가_아니다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/two-packages/tests")
	expected := append(lruTestNames(), "lru/two::TestTwo")
	sort.Strings(expected)
	control := r.runLang(t, goRequest("judge", dir(t, "go/two-packages/solution"), tests, expected))
	expectStatus(t, control, "passed", 200)
	t.Run("C23 init 의 패닉", func(t *testing.T) {
		got := r.runLang(t, goRequest("judge", dir(t, "go/two-packages/init-panic"), tests, expected))
		expectReason(t, got, "incomplete", "no_result", 200)
	})
	t.Run("C24 init 의 os.Exit(0)", func(t *testing.T) {
		got := r.runLang(t, goRequest("judge", dir(t, "go/two-packages/init-exit"), tests, expected))
		expectReason(t, got, "incomplete", "missing_tests", 200)
	})
}

// C25 · 받아들인 한계 L4 · 설계 (자)-8: 패키지 여덟 — 앞 패키지의 제출 init 이 펼친 빌드 캐시를 흔들어도(새 파일은 0바이트로 · 링크는 지움)
// 통과가 아니다. 이 PC 에서 10번 모두 incomplete · no_result 였다(12-23 — 출력에는 뒤 패키지들의 "[build failed]": 테스트 없이 실패한 패키지(R10) ·
// 끝이 없는 패키지(R12) 어느 쪽이든 no_result). 대조: 같은 문제의 모범 답안은 passed.
// 깨지면 빨강: R10 · R12 를 빼면 잘리거나 테스트 없이 실패한 결과가 판정에 쓰인다(missing_tests 등).
func TestGo_앞_패키지가_빌드_캐시를_흔들어도_통과가_아니다(t *testing.T) {
	r := goRunner(t)
	tests := dir(t, "go/eight-packages/tests")
	var expected []string
	for _, name := range []string{"a", "b", "c", "d", "e", "f", "g", "h"} {
		expected = append(expected, "lru/"+name+"::TestX")
	}
	control := r.runLang(t, langReq{Language: goLang, Mode: "judge", Files: dir(t, "go/eight-packages/solution"), Tests: tests, Expected: expected, Limit: 60})
	expectStatus(t, control, "passed", 200)
	got := r.runLang(t, langReq{Language: goLang, Mode: "judge", Files: dir(t, "go/eight-packages/tamper"), Tests: tests, Expected: expected, Limit: 60})
	expectReason(t, got, "incomplete", "no_result", 200)
	goHealthyAfter(t, r)
}

// I15: 벽시계의 마감 = 실행의 시작 + time_limit_seconds + 준비 여유 10초 — 빌드 · 테스트 단계가 모두 이 마감 하나 안이다.
// 정확한 마감은 단위 TestRunDeadline_… 가 본다. 여기서는 벽시계가 느린 호스트에서도 흔들리지 않는 쪽만 본다:
// ① 상한 5초에 끝나지 않는 테스트 → timeout 이고, 요청부터 응답까지 15초(상한 + 준비 여유) 이상이다(마감 전에는 끊지 않는다 — 느려져도 짧아지지 않는다).
// 위 끝은 넉넉히 45초(마감 15초 + 뒷정리 · 바쁜 호스트의 여유 30초) — 마감을 크게 늘린 것만 잡는다.
// ② 상한 5초에 1초 자는 테스트 → passed(빌드 · 테스트가 마감 15초 안에서 넉넉히 끝난다 — 이 PC 에서 3초 안팎).
// 깨지면 빨강: 마감에서 준비 여유를 빼면 ① 의 아래 끝 · 마감을 크게 늘리면 ① 의 위 끝 · 빌드 단계에 따로 짧은 상한을 두면 ②.
func TestGo_시간_상한은_실행의_시작부터_상한과_준비_여유까지다(t *testing.T) {
	r := goRunner(t)
	t.Run("끝나지 않는 테스트는 timeout", func(t *testing.T) {
		start := time.Now()
		got := r.runLang(t, langReq{Language: goLang, Mode: "baseline", Files: dir(t, "go/lru/solution"), Tests: merge(dir(t, "go/lru/tests"), dir(t, "go/time/spin")...), Limit: 5})
		elapsed := time.Since(start)
		expectStatus(t, got, "timeout", 200)
		if elapsed < 15*time.Second || elapsed > 45*time.Second {
			t.Fatalf("걸린 시간 %v — 15초(상한 5초 + 준비 여유 10초) 이상 · 45초 안이어야 한다", elapsed)
		}
		waitNoOwnContainers(t, 5*time.Second)
	})
	t.Run("상한 5초에 1초 자는 테스트는 passed", func(t *testing.T) {
		got := r.runLang(t, langReq{Language: goLang, Mode: "baseline", Files: dir(t, "go/lru/solution"), Tests: merge(dir(t, "go/lru/tests"), dir(t, "go/time/sleep-one")...), Limit: 5})
		expectStatus(t, got, "passed", 200)
	})
	goHealthyAfter(t, r)
}

// 받아들인 한계 L7 · Q3: 테스트가 많이 찍어 결과 파일이 1MiB 를 넘으면 정직한 풀이도 incomplete · no_result 이고, 고정 명령이 알림 줄을 찍는다.
// 깨지면 빨강: 고정 명령의 알림 줄(28행)을 빼면 출력에 알림이 없다.
func TestGo_결과_파일이_1MiB를_넘으면_no_result이고_알림이_보인다(t *testing.T) {
	r := goRunner(t)
	got := r.runLang(t, goRequest("baseline", dir(t, "go/lru/solution"), merge(dir(t, "go/lru/tests"), dir(t, "go/flood")...), nil))
	expectReason(t, got, "incomplete", "no_result", 200)
	if !strings.Contains(got.Output, "1MiB") {
		t.Fatalf("출력에 결과 파일이 1MiB 를 넘었다는 알림이 없다:\n%s", tail(got.Output, 1500))
	}
	goHealthyAfter(t, r)
}

// 명세 §27 "실행 줄에 language": go 도 실행 줄에 language= 를 싣는다.
func TestGo_실행_줄에_language를_싣는다(t *testing.T) {
	r := goRunner(t)
	id := "bb-go-" + randHex(6)
	got := r.sendWith(t, goRequest("baseline", dir(t, "go/lru/solution"), dir(t, "go/lru/tests"), nil).body(), map[string]string{"X-Request-Id": id})
	expectStatus(t, got, "passed", 200)
	waitForRunLine(t, r, id, "language=go")
}
