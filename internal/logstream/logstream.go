// logstream 은 러너의 로그 줄을 표준 오류에 그대로 쓰고, 같은 줄을 Redis Stream 에도 넣는다(관측 서버가 모은다).
// 줄의 꼴은 로그 규약 `requestId:server-name:message`, 명령은 `XADD <stream> MAXLEN ~ 10000 * level <수준> line <줄>`.
// 외부 redis 클라이언트 없이 RESP 를 직접 쓴다(ci-cd internal/shared/logger.go · stream.go 와 같은 방식).
//
// 채점의 응답이 로그 소켓 때문에 늦지 않게: Write 는 출력에 쓰고 줄을 큐에 넣고 바로 돌아온다(큐가 차면 그 줄은 스트림에 넣지 않는다).
// 보내기는 고루틴 하나가 하고, 연결 · 쓰기 · 응답 읽기에 시간 제한이 있으며, 실패하면 pauseAfterFailure 동안 보내지 않고 버린다.
package logstream

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

// 테스트가 New 앞에서 줄일 수 있는 값.
var (
	sendTimeout       = 300 * time.Millisecond // 연결 한 번 · 쓰기와 응답 읽기 한 번의 기한
	pauseAfterFailure = 30 * time.Second       // 보내기가 실패한 뒤 보내지 않는 동안
	// 단순화: 보내지 못한 줄을 1024 줄까지만 쌓는다, 넘으면 그 줄은 스트림에 넣지 않는다(출력에는 남는다) — 채점 한 번이 남기는 줄이 늘어 모자라면 늘린다.
	queueCapacity = 1024
)

const (
	defaultServerName = "practice-runner"
	defaultStream     = "logs"
	streamMaxLength   = "10000"
	// lineServiceName 은 러너의 요청 줄이 출력에 쓰는 서버 이름 칸(`<추적 ID>:runner:…` — httpapi). 스트림에는 SERVER_NAME 으로 바꿔 싣는다.
	lineServiceName = "runner"
	// noRequestID 는 요청과 무관한 줄의 requestId.
	noRequestID = "-"
)

// outputLinePattern 은 log.Logger(LstdFlags|Lmicroseconds)가 쓴 줄을 나눈다: 시각 · 수준 낱말 · `<추적 ID>:runner:` · 나머지.
// 시각 · 수준 · 추적 ID 는 없을 수 있고, 어떤 줄에도 맞는다.
var outputLinePattern = regexp.MustCompile(`(?s)^(?:\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)? )?(?:(INFO|WARN|ERROR) )?(?:([A-Za-z0-9._-]{1,128}):` + lineServiceName + `:)?(.*)$`)

// levels 는 출력의 수준 낱말을 스트림의 수준으로 바꾼다. 수준 낱말이 없는 줄은 info.
var levels = map[string]string{"INFO": "info", "WARN": "warning", "ERROR": "error"}

type streamEntry struct {
	level string
	line  string
}

// Writer 는 log.Logger 의 출력이다. log.Logger 는 줄 하나마다 Write 를 한 번 부른다.
type Writer struct {
	output       io.Writer
	serverName   string
	stream       string
	redisAddress string // host:port — "" 이면 보내지 않는다
	entries      chan streamEntry
	pending      atomic.Int64 // 큐에 넣었고 아직 보내기(또는 버리기)가 끝나지 않은 줄
}

// New 는 SERVER_NAME · LOG_REDIS_URL · LOG_STREAM 을 읽는다. LOG_REDIS_URL 이 비었거나 읽을 수 없으면 출력에만 쓴다(지금과 같다).
func New(output io.Writer, getenv func(string) string) *Writer {
	writer := &Writer{
		output:       output,
		serverName:   getenv("SERVER_NAME"),
		stream:       getenv("LOG_STREAM"),
		redisAddress: redisAddress(getenv("LOG_REDIS_URL")),
	}
	if writer.serverName == "" {
		writer.serverName = defaultServerName
	}
	if writer.stream == "" {
		writer.stream = defaultStream
	}
	if writer.redisAddress != "" {
		writer.entries = make(chan streamEntry, queueCapacity)
		go writer.sendEntries()
	}
	return writer
}

// Write 는 줄을 출력에 그대로 쓰고, 보낼 곳이 있으면 스트림의 줄을 큐에 넣는다 — 기다리지 않는다.
func (writer *Writer) Write(chunk []byte) (int, error) {
	written, err := writer.output.Write(chunk)
	if writer.entries != nil {
		entry := writer.streamEntryOf(string(chunk))
		writer.pending.Add(1)
		select {
		case writer.entries <- entry:
		default:
			writer.pending.Add(-1)
		}
	}
	return written, err
}

// Flush 는 큐의 줄이 다 보내질(또는 버려질) 때까지 timeout 까지 기다린다 — 프로세스가 끝나기 전에 부른다(뜨지 못한 까닭의 줄).
func (writer *Writer) Flush(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for writer.pending.Load() > 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

func (writer *Writer) streamEntryOf(outputLine string) streamEntry {
	parts := outputLinePattern.FindStringSubmatch(strings.TrimSuffix(outputLine, "\n"))
	level, known := levels[parts[1]]
	if !known {
		level = "info"
	}
	requestID := parts[2]
	if requestID == "" {
		requestID = noRequestID
	}
	return streamEntry{level: level, line: requestID + ":" + writer.serverName + ":" + parts[3]}
}

func (writer *Writer) sendEntries() {
	var pausedUntil time.Time
	for entry := range writer.entries {
		if !time.Now().Before(pausedUntil) {
			if err := writer.send(entry); err != nil {
				pausedUntil = time.Now().Add(pauseAfterFailure)
			}
		}
		writer.pending.Add(-1)
	}
}

func (writer *Writer) send(entry streamEntry) error {
	connection, err := net.DialTimeout("tcp", writer.redisAddress, sendTimeout)
	if err != nil {
		return err
	}
	defer connection.Close()
	if err := connection.SetDeadline(time.Now().Add(sendTimeout)); err != nil {
		return err
	}
	command := respArray("XADD", writer.stream, "MAXLEN", "~", streamMaxLength, "*", "level", entry.level, "line", entry.line)
	if _, err := io.WriteString(connection, command); err != nil {
		return err
	}
	reply, err := bufio.NewReader(connection).ReadString('\n')
	if err != nil {
		return err
	}
	if strings.HasPrefix(reply, "-") {
		return errors.New("redis error reply: " + strings.TrimSpace(reply[1:]))
	}
	return nil
}

func respArray(parts ...string) string {
	var builder strings.Builder
	fmt.Fprintf(&builder, "*%d\r\n", len(parts))
	for _, part := range parts {
		fmt.Fprintf(&builder, "$%d\r\n%s\r\n", len(part), part)
	}
	return builder.String()
}

// redisAddress 는 LOG_REDIS_URL(redis://host:port)의 host:port. 비었거나 읽을 수 없으면 "".
func redisAddress(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return parsed.Host
}
