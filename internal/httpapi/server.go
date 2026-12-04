// Package httpapi 는 러너의 길(POST /runs · GET /health · GET /usage)과 접속 줄을 둔다(명세 §14 · TESTING.md "정한 것").
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"runner/internal/execution"
	"runner/internal/language"
	"runner/internal/submission"
	"runner/internal/usage"
	"runner/internal/verdict"
)

// MaxRequestBodyBytes 는 요청 몸의 상한(명세 §15 — 넘으면 413, 다 읽지 않는다).
const MaxRequestBodyBytes = 4 << 20

// Server 는 러너의 HTTP 처리.
type Server struct {
	RunSecret      string
	SettingsSecret string // 비면 /usage 는 늘 401
	Runtime        func(ctx context.Context) string
	Executor       *execution.Executor
	Cleaner        *execution.Cleaner
	Usage          *usage.Counter
	Logger         *log.Logger // 실행 줄 · 오류 줄(표준 오류)

	running atomic.Int32 // 지금 도는 실행의 수(0 또는 1)
}

// Handler 는 길과 접속 줄의 감싸개를 묶는다.
func (server *Server) Handler(accessLog io.Writer) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /runs", server.handleRuns)
	mux.HandleFunc("GET /health", server.handleHealth)
	mux.HandleFunc("GET /usage", server.handleUsage)
	return withAccessLog(mux, accessLog)
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	encoded, err := json.Marshal(body)
	if err != nil {
		status, encoded = http.StatusInternalServerError, []byte(`{"status":"runner_error"}`)
	}
	writer.Header().Set("Content-Type", "application/json")
	writer.Header().Set("Content-Length", strconv.Itoa(len(encoded)))
	writer.WriteHeader(status)
	_, _ = writer.Write(encoded)
}

// refuseBeforeBody 는 몸을 읽지 않고 답한다 — 연결을 닫아 남은 몸을 받지 않는다.
func refuseBeforeBody(writer http.ResponseWriter, status int, statusWord string) {
	writer.Header().Set("Connection", "close")
	writeJSON(writer, status, map[string]string{"status": statusWord})
}

func secretMatches(given, configured string) bool {
	if configured == "" || given == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(given), []byte(configured)) == 1
}

// runResponse 는 실행한 요청의 응답(TESTING.md "응답").
type runResponse struct {
	Status           string               `json:"status"`
	Reason           string               `json:"reason"`
	Detail           string               `json:"detail,omitempty"`
	Tests            []verdict.TestResult `json:"tests"`
	Output           string               `json:"output"`
	OutputTruncated  bool                 `json:"output_truncated"`
	DurationSeconds  float64              `json:"duration_seconds"`
	OverwrittenPaths []string             `json:"overwritten_paths"`
	Runtime          string               `json:"runtime"`
	Notice           string               `json:"notice"`
}

func (server *Server) handleRuns(writer http.ResponseWriter, request *http.Request) {
	// 비밀값은 몸을 읽기 전에 본다(명세 §14).
	if !secretMatches(request.Header.Get("X-Runner-Secret"), server.RunSecret) {
		refuseBeforeBody(writer, http.StatusUnauthorized, "unauthorized")
		return
	}
	if request.ContentLength > MaxRequestBodyBytes {
		refuseBeforeBody(writer, http.StatusRequestEntityTooLarge, "too_large")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(writer, request.Body, MaxRequestBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			refuseBeforeBody(writer, http.StatusRequestEntityTooLarge, "too_large")
			return
		}
		// 몸을 다 받지 못했다 — 접속 줄의 상태도 실제로 보낸 400 이 된다(명세 §16).
		server.Logger.Printf("WARN %s:runner:몸을 읽지 못했다: %v", requestIDOf(request), err)
		writer.Header().Set("Connection", "close")
		writeJSON(writer, http.StatusBadRequest, map[string]string{"status": "invalid_input", "reason": "bad_body", "detail": "몸을 다 받지 못했다"})
		return
	}

	parsed, invalid := submission.Parse(body)
	if invalid != nil {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]string{"status": "invalid_input", "reason": string(invalid.Reason), "detail": invalid.Detail})
		return
	}
	// 켠 언어(RUNNER_LANGUAGES)만 받는다 — Parse 는 러너가 아는 이름인지만 봤다(명세 §26).
	if _, enabled := server.Executor.Images[parsed.Language]; !enabled {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]string{"status": "invalid_input", "reason": string(submission.ReasonBadLanguage), "detail": "language " + parsed.Language + " 는 이 러너에서 켜지 않았다(RUNNER_LANGUAGES)"})
		return
	}
	if rejected := parsed.RejectedPaths(); len(rejected) > 0 {
		writeJSON(writer, http.StatusUnprocessableEntity, map[string]any{"status": "rejected", "rejected_paths": rejected})
		return
	}
	// 동시에 하나 — 기다리게 하지 않는다(명세 §2 · §14).
	if !server.running.CompareAndSwap(0, 1) {
		writeJSON(writer, http.StatusTooManyRequests, map[string]string{"status": "busy"})
		return
	}
	defer server.running.Store(0)
	server.execute(writer, request, parsed)
}

func (server *Server) execute(writer http.ResponseWriter, request *http.Request, parsed *submission.Submission) {
	requestID := requestIDOf(request)
	runtime := server.Runtime(request.Context())
	settings, _ := language.Lookup(parsed.Language)
	respond := func(status int, result execution.Result) {
		tests := result.Tests
		if tests == nil {
			tests = []verdict.TestResult{}
		}
		writeJSON(writer, status, runResponse{
			Status: result.Status, Reason: result.Reason, Detail: result.Detail, Tests: tests,
			Output: result.Output, OutputTruncated: result.OutputTruncated, DurationSeconds: result.Duration.Seconds(),
			OverwrittenPaths: parsed.OverwrittenPaths(), Runtime: runtime, Notice: settings.Notice,
		})
	}

	// 끝의 차례(TESTING.md "판정"): 하루 상한(429) → 러너의 오류(503). 바쁨은 부르는 쪽이 먼저 봤다.
	reached, err := server.Usage.LimitReached()
	if err != nil {
		server.Logger.Printf("ERROR %s:runner:실행 status=runner_error reason=state_error language=%s %v", requestID, parsed.Language, err)
		respond(http.StatusServiceUnavailable, execution.Result{Status: verdict.StatusRunnerError, Reason: "state_error", Detail: "하루 수를 읽지 못했다"})
		return
	}
	if reached {
		writeJSON(writer, http.StatusTooManyRequests, map[string]string{"status": "limit_reached"})
		return
	}
	// 요청한 언어의 이미지만 본다 — 다른 언어의 이미지가 없어도 이 언어는 돈다(명세 §27).
	present, err := server.Executor.ImagePresent(request.Context(), parsed.Language)
	// 이미지 · 런타임을 묻는 사이에 끊겼으면 엔진의 오류가 아니라 끊긴 까닭으로 끝낸다(명세 §17 — 가르는 곳은 execution.Interrupted 하나).
	if interruptedResult, isInterrupted := execution.Interrupted(request.Context()); isInterrupted {
		server.finish(requestID, parsed, interruptedResult, respond)
		return
	}
	if err != nil || !present {
		detail := "이미지 " + server.Executor.Images[parsed.Language] + " 가 엔진에 없다(받아 오지 않는다)"
		reason := "image_missing"
		if err != nil {
			detail, reason = "이미지 조회: "+err.Error(), "engine_error"
		}
		server.Logger.Printf("ERROR %s:runner:실행 status=runner_error reason=%s language=%s %s", requestID, reason, parsed.Language, detail)
		respond(http.StatusServiceUnavailable, execution.Result{Status: verdict.StatusRunnerError, Reason: reason, Detail: detail})
		return
	}
	if err := server.Usage.Start(); err != nil {
		if errors.Is(err, usage.ErrLimitReached) {
			writeJSON(writer, http.StatusTooManyRequests, map[string]string{"status": "limit_reached"})
			return
		}
		server.Logger.Printf("ERROR %s:runner:실행 status=runner_error reason=state_error language=%s %v", requestID, parsed.Language, err)
		respond(http.StatusServiceUnavailable, execution.Result{Status: verdict.StatusRunnerError, Reason: "state_error", Detail: "하루 수를 기록하지 못했다"})
		return
	}

	server.finish(requestID, parsed, server.Executor.Run(request.Context(), parsed), respond)
}

// finish 는 실행의 끝을 결과별 수에 세고(끊긴 것은 cancelled) 실행 줄을 남긴 뒤 답한다 — 클라이언트가 끊었으면 답하지 않는다.
// 실행 앞 단계에서 끊긴 것도 이 길로 끝낸다(하루 수의 start 는 세지 않았다 — 결과별 수에만 든다).
func (server *Server) finish(requestID string, parsed *submission.Submission, result execution.Result, respond func(int, execution.Result)) {
	statusWord := result.Status
	if result.Cancelled {
		statusWord = "cancelled"
	}
	if err := server.Usage.Finish(statusWord); err != nil {
		server.Logger.Printf("ERROR %s:runner:실행의 결과를 기록하지 못했다: %v", requestID, err)
	}
	// 실행 줄: 결과 · 걸린 시간 · 파일 수 — 제출의 내용은 싣지 않는다.
	level := "INFO"
	if result.Status == verdict.StatusRunnerError && !result.Cancelled {
		level = "ERROR"
	}
	server.Logger.Printf("%s %s:runner:실행 status=%s reason=%s language=%s mode=%s files=%d tests=%d results=%d exit_code=%d duration=%.3fs output_bytes_truncated=%t detail=%q",
		level, requestID, statusWord, result.Reason, parsed.Language, parsed.Mode, len(parsed.Files), len(parsed.Tests), len(result.Tests),
		result.ExitCode, result.Duration.Seconds(), result.OutputTruncated, result.Detail)
	if result.ExitCodeUnknown != "" {
		server.Logger.Printf("WARN %s:runner:실행 language=%s 종료 코드를 모른다(판정은 -1 로 — 종료 코드를 보는 언어에서는 passed 를 낮춘다) detail=%q",
			requestID, parsed.Language, result.ExitCodeUnknown)
	}
	if result.Cancelled {
		return // 받을 쪽이 없다
	}
	httpStatus := http.StatusOK
	if result.Status == verdict.StatusRunnerError {
		httpStatus = http.StatusServiceUnavailable
	}
	respond(httpStatus, result)
}

func (server *Server) handleHealth(writer http.ResponseWriter, request *http.Request) {
	ctx, cancel := context.WithTimeout(request.Context(), 5*time.Second)
	defer cancel()
	// 켠 언어마다 이미지가 있는가(명세 §27) — image_present 는 그 모두가 있을 때만 참.
	images := make(map[string]bool, len(server.Executor.Images))
	present, imageErr := true, error(nil)
	for name := range server.Executor.Images {
		found, err := server.Executor.ImagePresent(ctx, name)
		if err != nil {
			server.Logger.Printf("WARN %s:runner:헬스: 언어 %s 의 이미지 조회 실패: %v", requestIDOf(request), name, err)
			imageErr = err
		}
		images[name] = found
		present = present && found
	}
	var ownContainers any // 엔진에 닿지 못하면 null(모른다)
	count, listErr := server.Cleaner.OwnContainers(ctx)
	if listErr != nil {
		server.Logger.Printf("WARN %s:runner:헬스: 컨테이너 목록 실패: %v", requestIDOf(request), listErr)
	} else {
		ownContainers = count
	}
	// 거짓 정상을 말하지 않는다(명세 §16 · §27): 엔진에 닿지 못하거나 켠 언어의 이미지가 하나라도 없으면 503 degraded.
	engineReachable := imageErr == nil && listErr == nil
	status, httpStatus := "ok", http.StatusOK
	if !engineReachable || !present {
		status, httpStatus = "degraded", http.StatusServiceUnavailable
	}
	writeJSON(writer, httpStatus, map[string]any{
		"status":            status,
		"running":           server.running.Load(),
		"runtime":           server.Runtime(ctx),
		"engine_reachable":  engineReachable,
		"image_present":     present,
		"images":            images,
		"leaked_containers": server.Cleaner.LeakedContainers(),
		"own_containers":    ownContainers,
	})
}

func (server *Server) handleUsage(writer http.ResponseWriter, request *http.Request) {
	if !secretMatches(request.Header.Get("X-Runner-Settings-Secret"), server.SettingsSecret) {
		writeJSON(writer, http.StatusUnauthorized, map[string]string{"status": "unauthorized"})
		return
	}
	snapshot, err := server.Usage.Snapshot()
	if err != nil {
		server.Logger.Printf("ERROR %s:runner:사용량을 읽지 못했다: %v", requestIDOf(request), err)
		writeJSON(writer, http.StatusServiceUnavailable, map[string]string{"status": "runner_error"})
		return
	}
	writeJSON(writer, http.StatusOK, snapshot)
}
