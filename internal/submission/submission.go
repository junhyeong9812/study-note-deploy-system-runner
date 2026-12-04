// Package submission 은 POST /runs 의 몸을 읽고 검사한다(명세 §14 "입력의 검사" · TESTING.md "정한 것").
// 검사를 통과한 요청만 Submission 이 된다 — 엔진에 넘기는 값(이미지 · 명령 · 마운트 · 상한)은 여기에 없다.
package submission

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"runner/internal/language"
)

// 입력의 상한(명세 §14 — "까지"는 포함).
const (
	MaxFiles            = 200
	MaxFileBytes        = 256 << 10 // 262,144바이트(base64 를 푼 뒤)
	MaxTotalBytes       = 2 << 20   // 2,097,152바이트(제출 + 테스트)
	MaxPathDepth        = 32
	MinTimeLimitSeconds = 1
	MaxTimeLimitSeconds = 300
	MaxExpectedTests    = 2000
	ModeBaseline        = "baseline"
	ModeJudge           = "judge"
)

// Reason 은 422 invalid_input 의 까닭(계약의 낱말).
type Reason string

const (
	ReasonBadJSON          Reason = "bad_json"
	ReasonUnknownField     Reason = "unknown_field"
	ReasonBadMode          Reason = "bad_mode"
	ReasonBadLanguage      Reason = "bad_language"
	ReasonBadTimeLimit     Reason = "bad_time_limit"
	ReasonBadExpectedTests Reason = "bad_expected_tests"
	ReasonTooManyFiles     Reason = "too_many_files"
	ReasonFileTooLarge     Reason = "file_too_large"
	ReasonTotalTooLarge    Reason = "total_too_large"
	ReasonBadPath          Reason = "bad_path"
	ReasonPathTooDeep      Reason = "path_too_deep"
	ReasonPathConflict     Reason = "path_conflict"
	ReasonCaseConflict     Reason = "case_conflict"
	ReasonNotUTF8          Reason = "not_utf8"
	ReasonBadBase64        Reason = "bad_base64"
)

// InvalidInput 은 검사에서 걸린 까닭과 사람이 읽을 설명. 설명에 파일의 내용을 싣지 않는다(경로는 싣는다).
type InvalidInput struct {
	Reason Reason
	Detail string
}

func (invalid *InvalidInput) Error() string { return string(invalid.Reason) + ": " + invalid.Detail }

func invalidf(reason Reason, format string, arguments ...any) *InvalidInput {
	return &InvalidInput{Reason: reason, Detail: fmt.Sprintf(format, arguments...)}
}

// File 은 검사를 통과한 파일 하나(경로는 `/` 로 나눈 상대 경로 · 내용은 푼 바이트).
type File struct {
	Path    string
	Content []byte
}

// Submission 은 검사를 통과한 요청.
type Submission struct {
	Mode             string
	Language         string
	TimeLimitSeconds int
	Files            []File   // 제출물
	Tests            []File   // 문제의 tests/ — 실행 폴더의 루트에 놓인다
	ExpectedTests    []string // judge 일 때만
}

var allowedFields = map[string]bool{
	"mode": true, "language": true, "time_limit_seconds": true,
	"files": true, "tests": true, "expected_tests": true,
}

var allowedFileFields = map[string]bool{"path": true, "content_base64": true}

// Parse 는 몸을 읽어 검사한다. 걸리면 *InvalidInput.
func Parse(body []byte) (*Submission, *InvalidInput) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, invalidf(ReasonBadJSON, "몸이 JSON 객체가 아니다")
	}
	unknown := []string{}
	for name := range fields {
		if !allowedFields[name] {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return nil, invalidf(ReasonUnknownField, "모르는 칸: %s", strings.Join(unknown, ", "))
	}

	parsed := &Submission{}
	if !decodeString(fields["mode"], &parsed.Mode) || (parsed.Mode != ModeBaseline && parsed.Mode != ModeJudge) {
		return nil, invalidf(ReasonBadMode, "mode 는 baseline 또는 judge")
	}
	// 러너가 아는 이름인지만 본다 — 켰는지(RUNNER_LANGUAGES)는 HTTP 쪽이 본다.
	decoded := decodeString(fields["language"], &parsed.Language)
	if _, known := language.Lookup(parsed.Language); !decoded || !known {
		return nil, invalidf(ReasonBadLanguage, "language 는 %s 가운데 하나", strings.Join(language.Names(), " · "))
	}
	timeLimit, ok := decodeInteger(fields["time_limit_seconds"])
	if !ok || timeLimit < MinTimeLimitSeconds || timeLimit > MaxTimeLimitSeconds {
		return nil, invalidf(ReasonBadTimeLimit, "time_limit_seconds 는 %d~%d 의 정수", MinTimeLimitSeconds, MaxTimeLimitSeconds)
	}
	parsed.TimeLimitSeconds = int(timeLimit)

	if invalid := parseExpectedTests(parsed, fields["expected_tests"]); invalid != nil {
		return nil, invalid
	}
	var invalid *InvalidInput
	if parsed.Files, invalid = parseFiles("files", fields["files"]); invalid != nil {
		return nil, invalid
	}
	if parsed.Tests, invalid = parseFiles("tests", fields["tests"]); invalid != nil {
		return nil, invalid
	}
	if invalid := checkLimits(parsed); invalid != nil {
		return nil, invalid
	}
	if invalid := checkConflicts(parsed); invalid != nil {
		return nil, invalid
	}
	return parsed, nil
}

func isAbsent(raw json.RawMessage) bool {
	return len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func decodeString(raw json.RawMessage, target *string) bool {
	if isAbsent(raw) {
		return false
	}
	return json.Unmarshal(raw, target) == nil
}

// decodeInteger 는 JSON 의 수가 정수일 때만 받는다(1.5 · "5" 는 아니다).
func decodeInteger(raw json.RawMessage) (int64, bool) {
	trimmed := bytes.TrimSpace(raw)
	if isAbsent(raw) || trimmed[0] == '"' { // json.Number 는 "5" 같은 글도 받으므로 글은 먼저 뺀다
		return 0, false
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.UseNumber()
	var number json.Number
	if decoder.Decode(&number) != nil {
		return 0, false
	}
	value, err := number.Int64()
	if err != nil {
		return 0, false
	}
	return value, true
}

func parseExpectedTests(parsed *Submission, raw json.RawMessage) *InvalidInput {
	if parsed.Mode == ModeBaseline {
		if raw != nil { // 칸이 있으면 null 이어도 준 것이다(명세 §16)
			return invalidf(ReasonBadExpectedTests, "baseline 에는 expected_tests 를 주지 않는다")
		}
		return nil
	}
	var names []string
	if isAbsent(raw) || json.Unmarshal(raw, &names) != nil {
		return invalidf(ReasonBadExpectedTests, "judge 에는 expected_tests(이름의 배열)가 필요하다")
	}
	if len(names) < 1 || len(names) > MaxExpectedTests {
		return invalidf(ReasonBadExpectedTests, "expected_tests 는 1~%d개", MaxExpectedTests)
	}
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if name == "" {
			return invalidf(ReasonBadExpectedTests, "expected_tests 에 빈 이름")
		}
		if seen[name] {
			return invalidf(ReasonBadExpectedTests, "expected_tests 에 같은 이름이 두 번")
		}
		seen[name] = true
	}
	parsed.ExpectedTests = names
	return nil
}

// parseFiles 는 [{path, content_base64}] 를 푼다. 없거나 null 이면 빈 목록.
func parseFiles(field string, raw json.RawMessage) ([]File, *InvalidInput) {
	if isAbsent(raw) {
		return nil, nil
	}
	var entries []map[string]json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, invalidf(ReasonBadJSON, "%s 는 {path, content_base64} 의 배열", field)
	}
	if len(entries) > MaxFiles {
		return nil, invalidf(ReasonTooManyFiles, "파일은 제출 + 테스트 %d개까지", MaxFiles)
	}
	files := make([]File, 0, len(entries))
	for index, entry := range entries {
		for name := range entry {
			if !allowedFileFields[name] {
				return nil, invalidf(ReasonUnknownField, "%s[%d] 의 모르는 칸: %s", field, index, name)
			}
		}
		var path, encoded string
		if !decodeString(entry["path"], &path) {
			return nil, invalidf(ReasonBadPath, "%s[%d] 의 path 가 글이 아니다", field, index)
		}
		if invalid := checkPath(path); invalid != nil {
			return nil, invalid
		}
		if !decodeString(entry["content_base64"], &encoded) {
			return nil, invalidf(ReasonBadBase64, "%s 의 content_base64 가 글이 아니다", path)
		}
		content, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, invalidf(ReasonBadBase64, "%s 의 content_base64 가 표준 base64 가 아니다", path)
		}
		if len(content) > MaxFileBytes {
			return nil, invalidf(ReasonFileTooLarge, "%s 가 %d바이트를 넘는다", path, MaxFileBytes)
		}
		if !utf8.Valid(content) {
			return nil, invalidf(ReasonNotUTF8, "%s 의 내용이 UTF-8 이 아니다", path)
		}
		files = append(files, File{Path: path, Content: content})
	}
	return files, nil
}

var pathSegmentPattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// checkPath 는 경로 하나의 꼴을 본다(`/` 로 나눈 상대 경로 · 조각은 [A-Za-z0-9._-]+ · `.` 으로 시작하지 않음 · 깊이 32).
func checkPath(path string) *InvalidInput {
	if path == "" {
		return invalidf(ReasonBadPath, "빈 경로")
	}
	if strings.HasPrefix(path, "/") {
		return invalidf(ReasonBadPath, "절대 경로: %q", path)
	}
	segments := strings.Split(path, "/")
	for _, segment := range segments {
		if segment == "" || !pathSegmentPattern.MatchString(segment) || strings.HasPrefix(segment, ".") {
			return invalidf(ReasonBadPath, "경로의 조각이 허용 밖이다: %q", path)
		}
	}
	if len(segments) > MaxPathDepth {
		return invalidf(ReasonPathTooDeep, "경로의 깊이가 %d 를 넘는다", MaxPathDepth)
	}
	return nil
}

func checkLimits(parsed *Submission) *InvalidInput {
	if len(parsed.Files)+len(parsed.Tests) > MaxFiles {
		return invalidf(ReasonTooManyFiles, "파일은 제출 + 테스트 %d개까지", MaxFiles)
	}
	total := 0
	for _, list := range [][]File{parsed.Files, parsed.Tests} {
		for _, file := range list {
			total += len(file.Content)
		}
	}
	if total > MaxTotalBytes {
		return invalidf(ReasonTotalTooLarge, "제출 + 테스트의 합이 %d바이트를 넘는다", MaxTotalBytes)
	}
	return nil
}

// checkConflicts 는 겹치는 경로와 대소문자만 다른 경로를 본다.
// files 와 tests 의 같은 경로는 겹침이 아니라 덮어쓰기다(테스트가 이긴다).
func checkConflicts(parsed *Submission) *InvalidInput {
	filePaths := map[string]bool{}
	for _, list := range [][]File{parsed.Files, parsed.Tests} {
		seen := map[string]bool{}
		for _, file := range list {
			if seen[file.Path] {
				return invalidf(ReasonPathConflict, "같은 경로가 두 번: %q", file.Path)
			}
			seen[file.Path] = true
			filePaths[file.Path] = true
		}
	}
	directories := map[string]bool{}
	for path := range filePaths {
		for index := strings.Index(path, "/"); index >= 0; index = nextSlash(path, index) {
			directories[path[:index]] = true
		}
	}
	for path := range filePaths {
		if directories[path] {
			return invalidf(ReasonPathConflict, "파일이면서 폴더인 경로: %q", path)
		}
	}
	byLowerCase := map[string]string{}
	for _, set := range []map[string]bool{filePaths, directories} {
		for path := range set {
			lower := strings.ToLower(path)
			if other, found := byLowerCase[lower]; found && other != path {
				return invalidf(ReasonCaseConflict, "대소문자만 다른 경로: %q · %q", other, path)
			}
			byLowerCase[lower] = path
		}
	}
	return nil
}

func nextSlash(path string, previous int) int {
	next := strings.Index(path[previous+1:], "/")
	if next < 0 {
		return -1
	}
	return previous + 1 + next
}

// OverwrittenPaths 는 제출과 테스트가 같은 경로라 테스트의 것으로 덮인 경로(정렬 · 없으면 빈 배열).
func (parsed *Submission) OverwrittenPaths() []string {
	testPaths := map[string]bool{}
	for _, file := range parsed.Tests {
		testPaths[file.Path] = true
	}
	overwritten := []string{}
	for _, file := range parsed.Files {
		if testPaths[file.Path] {
			overwritten = append(overwritten, file.Path)
		}
	}
	sort.Strings(overwritten)
	return overwritten
}
