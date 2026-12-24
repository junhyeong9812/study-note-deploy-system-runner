package verdict

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// rustRecord 는 이미지의 스크립트(images/rust/runner-rust-each)가 적는 결과 파일의 한 줄.
// 바이너리(테스트 파일)마다 start 하나 · 테스트마다 test 하나 · end 하나다. ExitCode 는 칸이 없는 줄을 0 으로 읽지 않으려고 포인터다.
type rustRecord struct {
	Kind         string `json:"kind"`
	Target       string `json:"target"`
	Name         string `json:"name"`
	ExitCode     *int   `json:"exit_code"`
	Milliseconds int64  `json:"milliseconds"`
	Output       string `json:"output"` // 표준 출력 + 오류의 끝부분(base64)
}

// Rust 의 테스트 도구(libtest)가 테스트 하나를 돌리고 찍는 완료 줄의 머리와, 실패한 테스트의 종료 코드(rustc 1.100.1 — 실측).
// 사람이 읽는 글이라 판이 오르며 바뀔 수 있다 — 그때는 모든 테스트가 error 가 되어 거짓 통과로 가지 않는다.
const (
	rustPassedLine     = "test result: ok. 1 passed; 0 failed; 0 ignored;"
	rustIgnoredLine    = "test result: ok. 0 passed; 0 failed; 1 ignored;"
	rustFailedExitCode = 101
)

// ParseRustTests 는 테스트마다 프로세스 하나로 돌린 결과 파일을 읽는다(설계 p7-5c-rust-design.md 2.3 의 P1 ~ P9).
// 이름 = <테스트 파일의 이름>::<모듈>::<함수>. 통과는 종료 코드 0 과 완료 줄이 함께 있을 때만이다 — exit(0) 으로 도중에 끝난 테스트는 error 다.
// 같은 이름이 둘이면 두 줄 그대로 둔다(Judge 가 duplicate_tests). 읽지 못한 줄이 하나라도 있거나 끝나지 않은 바이너리가 있으면 ErrUnreadable —
// 결과 전체를 버린다(부분 결과를 싣지 않는다).
func ParseRustTests(document []byte) ([]TestResult, error) {
	results := []TestResult{}
	ended := map[string]bool{} // start 를 본 target → end 를 보았는가
	for _, line := range bytes.Split(document, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		var record rustRecord
		if err := json.Unmarshal(line, &record); err != nil || record.Target == "" {
			return nil, ErrUnreadable // P1
		}
		if _, started := ended[record.Target]; !started && record.Kind != "start" {
			return nil, ErrUnreadable // start 가 없는 바이너리의 줄 — 스크립트는 그런 줄을 쓰지 않는다
		}
		switch record.Kind {
		case "start":
			ended[record.Target] = false
		case "end":
			ended[record.Target] = true
		case "test":
			output, err := base64.StdEncoding.DecodeString(record.Output)
			if err != nil || record.Name == "" || record.ExitCode == nil {
				return nil, ErrUnreadable // P1
			}
			results = append(results, rustResult(record, string(output)))
		default:
			return nil, ErrUnreadable // P1
		}
	}
	if len(ended) == 0 {
		return nil, ErrUnreadable // P8
	}
	for _, targetEnded := range ended {
		if !targetEnded {
			return nil, ErrUnreadable // P8: 스크립트가 도중에 죽었다
		}
	}
	return results, nil
}

// rustResult 는 테스트 하나의 종료 코드와 출력을 결과로 바꾼다(P3 ~ P7).
func rustResult(record rustRecord, output string) TestResult {
	result := TestResult{Name: record.Target + "::" + record.Name}
	if record.Milliseconds > 0 {
		result.DurationSeconds = float64(record.Milliseconds) / 1000
	}
	exitCode, note := *record.ExitCode, "" // note 는 러너가 출력 앞에 붙이는 한 줄
	switch {
	case exitCode == 0 && hasLineStartingWith(output, rustPassedLine): // P4
		result.Outcome = OutcomePassed
		return result
	case exitCode == 0 && hasLineStartingWith(output, rustIgnoredLine): // P5
		result.Outcome = OutcomeSkipped
	case exitCode == 0: // P6
		result.Outcome = OutcomeError
		note = "runner: 테스트가 끝나기 전에 프로세스가 끝났다(종료 코드 0 인데 완료 줄이 없다 — exit(0) 등)\n"
	case exitCode == rustFailedExitCode: // P3
		result.Outcome = OutcomeFailed
	default: // P7
		result.Outcome = OutcomeError
		note = fmt.Sprintf("runner: 테스트의 프로세스가 종료 코드 %d 로 끝났다%s\n", exitCode, rustExitCodeHints[exitCode])
	}
	result.Message = note + endOfUTF8(rustFailureText(output, record.Name), MaxMessageBytes-len(note))
	return result
}

// endOfUTF8 은 뒤에서 limit 바이트까지, 글자를 가르지 않게 남긴다 — 비정상 종료의 까닭(has overflowed its stack 등)은 출력의 끝에 있다.
func endOfUTF8(text string, limit int) string {
	text = toValidUTF8(text)
	if len(text) <= limit {
		return text
	}
	start := len(text) - limit
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}

var rustExitCodeHints = map[int]string{
	134: "(SIGABRT — abort · 스택 넘침)",
	137: "(SIGKILL)",
	139: "(SIGSEGV — 잘못된 메모리 접근)",
}

// rustFailureText 는 붙잡힌 출력의 머리(---- <이름> stdout ----) 다음 줄부터. 그 머리가 없으면(비정상 종료 · 긴 출력의 끝만 남음) 출력 전체.
func rustFailureText(output, name string) string {
	header := "---- " + name + " stdout ----\n"
	if strings.HasPrefix(output, header) {
		return output[len(header):]
	}
	if _, after, found := strings.Cut(output, "\n"+header); found {
		return after
	}
	return output
}

func hasLineStartingWith(text, prefix string) bool {
	return strings.HasPrefix(text, prefix) || strings.Contains(text, "\n"+prefix)
}
