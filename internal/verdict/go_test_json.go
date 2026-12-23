package verdict

import (
	"bytes"
	"encoding/json"
	"strings"
)

// goTestEvent 는 go test -json 의 이벤트 한 줄(cmd/test2json). 모르는 칸은 버린다 — Go 의 판이 오르며 칸이 는다.
type goTestEvent struct {
	Action     string
	Package    string
	Test       string
	Elapsed    float64
	Output     string
	OutputType string
	ImportPath string
}

// goPackageState 는 패키지 하나를 읽은 것 — 시작함 · 끝남 · 결과 수 · 테스트 없이 실패함을 보려고 센다(설계 p7-5a R10 · R12).
type goPackageState struct {
	started, ended, failed bool
	resultCount            int
}

// goTestKey 는 한 패키지 안의 테스트 하나(Go 의 Test 값 그대로).
type goTestKey struct{ packagePath, test string }

// ParseGoTestJSON 은 go test -json 의 결과 파일(줄마다 JSON 객체 하나)을 읽는다(설계 p7-5a-go-design.md 3.1 (5) R0 ~ R15).
// 이름 = <패키지의 import 경로>::<조각>::<조각>… — Go 의 Test 값을 / 로 가르고 조각마다 \ → \\ · : → \: 로 적어 잇는다(goTestName).
// 상위와 하위 테스트를 모두 싣고, 같은 이름의 끝이 둘이면 두 줄 그대로 둔다(Judge 가 duplicate_tests).
// 읽지 못한 줄 · 끝이 없는 패키지 · 패키지의 끝이 하나도 없는 파일은 ErrUnreadable, 테스트 없이 실패한 패키지가 하나라도 있으면
// 다른 패키지에 결과가 있어도 ErrFailedSuiteWithoutTests 다 — 결과 전체를 버린다(부분 결과를 싣지 않는다).
func ParseGoTestJSON(document []byte) ([]TestResult, error) {
	results := []TestResult{}
	packages := map[string]*goPackageState{}
	packageOf := func(path string) *goPackageState {
		state := packages[path]
		if state == nil {
			state = &goPackageState{}
			packages[path] = state
		}
		return state
	}
	outputs := map[goTestKey]*strings.Builder{}
	var openRuns []goTestKey // 끝나지 않은 run 을 run 이벤트의 차례로(같은 이름이 다시 돌면 그 run 의 자리에 다시 든다 — R15)
	packageEnds := 0

	// R0: 받은 바이트 전부를 줄로 가른다 — bufio.Scanner 는 줄 상한(64KiB)에서 멈춰 뒤의 줄이 조용히 빠질 수 있다.
	for _, line := range bytes.Split(document, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var event goTestEvent
		if err := json.Unmarshal(line, &event); err != nil || event.Action == "" {
			return nil, ErrUnreadable // R1: 결과 파일은 go 명령만 쓴다 — 다른 것이 섞였으면 믿지 않는다
		}
		if event.Package == "" {
			if event.ImportPath != "" {
				continue // R2: build-output · build-fail — 그 패키지의 실패는 뒤따르는 패키지 fail 이 R10 으로 다룬다
			}
			return nil, ErrUnreadable // R3: 어느 패키지의 것인지 모르면 이름을 지을 수 없다
		}
		state := packageOf(event.Package)
		if event.Test == "" {
			switch event.Action {
			case "start": // R4
				state.started = true
			case "fail": // R10
				state.ended, state.failed = true, true
				packageEnds++
			case "pass", "skip": // R11 — 테스트 0개로 끝난 패키지도 그대로 둔다(출력의 글로 가르지 않는다)
				state.ended = true
				packageEnds++
			}
			continue
		}
		key := goTestKey{event.Package, event.Test}
		switch event.Action {
		case "run": // R5
			openRuns = append(openRuns, key)
		case "output": // R7 — frame 줄(=== RUN · --- PASS 등)은 빼고 이어 붙인다(test2json 이 긴 줄을 나눠 싣는다)
			if event.OutputType == "frame" {
				continue
			}
			if outputs[key] == nil {
				outputs[key] = &strings.Builder{}
			}
			outputs[key].WriteString(event.Output)
		case "pass", "fail", "skip": // R6
			result := TestResult{Name: goTestName(event.Package, event.Test), Outcome: goOutcomes[event.Action], DurationSeconds: event.Elapsed}
			output := takeOutput(outputs, key) // 같은 이름이 다시 돌면(-test.count) 그 출력은 새로 모은다
			if result.Outcome != OutcomePassed {
				result.Message = TruncateUTF8(output, MaxMessageBytes)
			}
			for index, open := range openRuns { // 끝은 그 이름의 가장 앞선 run 을 닫는다
				if open == key {
					openRuns = append(openRuns[:index], openRuns[index+1:]...)
					break
				}
			}
			results = append(results, result)
			state.resultCount++
		}
		// R9: pause · cont · bench · attr 등 그 밖의 Action 은 무시한다.
	}

	// R8: 시작만 있고 끝이 없는 테스트(패닉 · 끊긴 테스트)는 error — run 의 차례로 맨 뒤에.
	for _, key := range openRuns {
		message := takeOutput(outputs, key)
		if message != "" && !strings.HasSuffix(message, "\n") {
			message += "\n"
		}
		results = append(results, TestResult{
			Name: goTestName(key.packagePath, key.test), Outcome: OutcomeError,
			Message: TruncateUTF8(message+"runner: 이 테스트의 끝을 알리는 이벤트가 없다(패닉 · 끊긴 테스트)", MaxMessageBytes),
		})
		packages[key.packagePath].resultCount++
	}

	if packageEnds == 0 {
		return nil, ErrUnreadable // R13
	}
	failedWithoutTests := false
	for _, state := range packages {
		if state.started && !state.ended {
			return nil, ErrUnreadable // R12: go 가 도중에 죽었다
		}
		failedWithoutTests = failedWithoutTests || (state.failed && state.resultCount == 0)
	}
	if failedWithoutTests {
		return nil, ErrFailedSuiteWithoutTests // R10: 패키지마다 본다
	}
	return results, nil
}

var goOutcomes = map[string]string{"pass": OutcomePassed, "fail": OutcomeFailed, "skip": OutcomeSkipped}

func takeOutput(outputs map[goTestKey]*strings.Builder, key goTestKey) string {
	builder := outputs[key]
	if builder == nil {
		return ""
	}
	delete(outputs, key)
	return builder.String()
}

// goTestName 은 R14 의 이름: 조각 안의 \ 를 \\ 로 · : 를 \: 로(이 차례로) 적으면 조각 안의 : 는 늘 \ 뒤에 와서 :: 는 가르는 자리에만 있다 —
// Go 의 이름이 다르면 러너의 이름도 다르다. 패키지의 import 경로는 그대로 둔다(처음 :: 앞 = 화면이 묶는 패키지).
// 단순화: t.Run("x/y") 는 중첩처럼 보인다(…::x::y) — Go 가 한 실행 안의 온전한 이름이 겹치지 않게 #01 을 붙이므로(실측) 판정에는 해가 없다.
// 하위 테스트 이름에 / 를 쓰는 문제가 생기면 / 도 적는 꼴을 정한다.
func goTestName(packagePath, test string) string {
	segments := strings.Split(test, "/")
	for index, segment := range segments {
		segments[index] = strings.ReplaceAll(strings.ReplaceAll(segment, `\`, `\\`), ":", `\:`)
	}
	return packagePath + "::" + strings.Join(segments, "::")
}
