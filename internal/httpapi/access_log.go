package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// 접속 줄 — 통신 규약 v1 §3.4(ci-cd 앱이 쓰는 줄)의 15칸을 러너가 직접 쓴다(nginx 가 없다).
// 주소 · 쿼리 · 인증 머리글 · 몸은 싣지 않는다.

const serviceName = "runner"

// requestIDPattern 은 받는 추적 ID 의 꼴(TESTING.md "로그").
var requestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// methodPattern 은 접속 줄에 그대로 싣는 메서드의 꼴(규약 §3.4 — 그 밖은 "").
var methodPattern = regexp.MustCompile(`^[A-Z_-]{1,32}$`)

// knownCallers 는 이 러너를 부르는 쪽의 닫힌 목록(명세 §2 "부르는 쪽은 backend 뿐"). 지도의 표시에만 쓴다.
var knownCallers = map[string]bool{"backend": true}

const maxLoggedPathLength = 1024

type requestIDKey struct{}

// requestIDOf 는 접속 줄의 감싸개가 정한 추적 ID.
func requestIDOf(request *http.Request) string {
	if requestID, ok := request.Context().Value(requestIDKey{}).(string); ok {
		return requestID
	}
	return "-"
}

func newRequestID() string {
	bytes := make([]byte, 16)
	_, _ = rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

// statusRecorder 는 상태 코드와 쓴 몸의 바이트를 센다.
type statusRecorder struct {
	http.ResponseWriter
	status    int
	bytesSent int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	if recorder.status == 0 {
		recorder.status = status
	}
	recorder.ResponseWriter.WriteHeader(status)
}

func (recorder *statusRecorder) Write(chunk []byte) (int, error) {
	if recorder.status == 0 {
		recorder.status = http.StatusOK
	}
	written, err := recorder.ResponseWriter.Write(chunk)
	recorder.bytesSent += written
	return written, err
}

// Unwrap 은 http.ResponseController 가 안쪽의 연결에 닿게 한다(MaxBytesReader 가 연결을 닫을 때).
func (recorder *statusRecorder) Unwrap() http.ResponseWriter { return recorder.ResponseWriter }

type accessLine struct {
	Version        int         `json:"v"`
	Timestamp      json.Number `json:"ts"`
	RequestID      string      `json:"request_id"`
	Caller         string      `json:"caller"`
	Service        string      `json:"service"`
	Method         string      `json:"method"`
	Path           string      `json:"path"`
	PathTruncated  bool        `json:"path_truncated"`
	Status         int         `json:"status"`
	RequestTime    json.Number `json:"request_time"`
	UpstreamTime   string      `json:"upstream_time"`
	UpstreamStatus string      `json:"upstream_status"`
	Slot           string      `json:"slot"`
	BytesSent      int         `json:"bytes_sent"`
	Loopback       bool        `json:"loopback"`
}

func remoteAddress(request *http.Request) (netip.Addr, bool) {
	host, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil {
		return netip.Addr{}, false
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}, false
	}
	return address.Unmap(), true
}

// threeDecimals 는 초를 소수 셋째 자리까지 적은 JSON 의 수(규약 §3.1 — 소수는 정확히 세 자리).
func threeDecimals(seconds float64) json.Number {
	return json.Number(strconv.FormatFloat(seconds, 'f', 3, 64))
}

// withAccessLog 는 요청마다 추적 ID 를 정해 응답 머리글에 돌려주고, 응답을 마친 뒤 접속 줄 하나를 쓴다.
func withAccessLog(next http.Handler, output io.Writer) http.Handler {
	var outputMutex sync.Mutex
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		startedAt := time.Now()
		requestID := request.Header.Get("X-Request-Id")
		if !requestIDPattern.MatchString(requestID) {
			requestID = newRequestID()
		}
		writer.Header().Set("X-Request-Id", requestID)
		request = request.WithContext(context.WithValue(request.Context(), requestIDKey{}, requestID))
		recorder := &statusRecorder{ResponseWriter: writer}

		next.ServeHTTP(recorder, request)

		address, parsed := remoteAddress(request)
		caller := "outside"
		if name := request.Header.Get("X-Caller-Service"); parsed && (address.IsPrivate() || address.IsLoopback()) && knownCallers[name] {
			caller = name
		}
		method := request.Method
		if !methodPattern.MatchString(method) {
			method = ""
		}
		path := request.URL.EscapedPath()
		truncated := len(path) > maxLoggedPathLength
		if truncated {
			path = path[:maxLoggedPathLength]
		}
		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}
		finishedAt := time.Now()
		line, _ := json.Marshal(accessLine{
			Version: 1, Timestamp: threeDecimals(float64(finishedAt.UnixMilli()) / 1000), RequestID: requestID,
			Caller: caller, Service: serviceName, Method: method, Path: path, PathTruncated: truncated,
			Status: status, RequestTime: threeDecimals(finishedAt.Sub(startedAt).Seconds()),
			BytesSent: recorder.bytesSent, Loopback: parsed && address.IsLoopback(),
		})
		outputMutex.Lock()
		_, _ = output.Write(append(line, '\n'))
		outputMutex.Unlock()
	})
}
