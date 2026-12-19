// logstream 은 러너의 로그 줄을 표준 오류에 그대로 쓰고, 같은 줄을 Redis Stream 에도 넣는다(관측 서버가 모은다).
// 줄의 꼴은 로그 규약 `requestId:server-name:message`, 명령은 `XADD <stream> MAXLEN ~ 10000 * level <수준> line <줄>`.
// 외부 redis 클라이언트 없이 RESP 를 직접 쓴다(ci-cd internal/shared/logger.go · stream.go 와 같은 방식).
//
// 채점의 응답이 로그 소켓 때문에 늦지 않게: Write 는 출력에 쓰고 줄을 큐에 넣고 바로 돌아온다(큐가 차면 그 줄은 스트림에 넣지 않는다).
// 보내기는 고루틴 하나가 하고, 연결(sendTimeout)과 쓰기 · 응답 읽기(합쳐 sendTimeout)에 시간 제한이 있으며,
// 실패(연결 · 쓰기 실패 · 시간 초과 · XADD 의 정상 응답이 아닌 답)하면 pauseAfterFailure 동안 보내지 않고 버린다.
package logstream

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"regexp"
	"strconv"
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
	defaultRedisPort  = "6379"
	streamMaxLength   = "10000"
	// lineServiceName 은 러너의 요청 줄이 출력에 쓰는 서버 이름 칸(`<추적 ID>:runner:…` — httpapi). 스트림에는 SERVER_NAME 으로 바꿔 싣는다.
	lineServiceName = "runner"
	// noRequestID 는 요청과 무관한 줄의 requestId.
	noRequestID = "-"
	// observeRequestIDMaxLength 는 관측 서버의 파서가 requestId 칸으로 받는 길이의 끝(LogEntry.kt). 더 긴 추적 ID 는
	// 스트림에서 requestId 를 noRequestID 로 두고 내용 칸의 맨 앞에 싣는다 — 그러지 않으면 줄 전체가 서비스 unknown 으로 간다.
	observeRequestIDMaxLength = 80
)

// outputLinePattern 은 log.Logger(LstdFlags|Lmicroseconds)가 쓴 줄을 나눈다: 시각 · 수준 낱말 · `<추적 ID>:runner:` · 나머지.
// 시각 · 수준 · 추적 ID 는 없을 수 있고, 어떤 줄에도 맞는다.
var outputLinePattern = regexp.MustCompile(`(?s)^(?:\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}(?:\.\d+)? )?(?:(INFO|WARN|ERROR) )?(?:([A-Za-z0-9._-]{1,128}):` + lineServiceName + `:)?(.*)$`)

// levels 는 출력의 수준 낱말을 스트림의 수준으로 바꾼다. 수준 낱말이 없는 줄은 Write 면 info · LevelForUnleveled 로 받은 쪽이면 그 수준.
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

// New 는 SERVER_NAME · LOG_REDIS_URL · LOG_STREAM 을 읽는다. LOG_REDIS_URL 이 비었으면 출력에만 쓴다(지금과 같다).
// 비어 있지 않은데 쓸 수 없는 꼴이면 보내지 않고, 출력에 WARN 한 줄(주소의 글자는 싣지 않는다 — 비밀번호가 들 수 있다)을 직접 쓴다.
func New(output io.Writer, getenv func(string) string) *Writer {
	address, problem := redisAddress(getenv("LOG_REDIS_URL"))
	writer := &Writer{
		output:       output,
		serverName:   getenv("SERVER_NAME"),
		stream:       getenv("LOG_STREAM"),
		redisAddress: address,
	}
	if problem != "" {
		// 로거를 거치지 않고 출력에 바로 쓴다 — 보내기가 꺼졌으니 스트림으로 가지 않는다. 꼴은 log.Logger(LstdFlags|Lmicroseconds)의 줄과 같다.
		fmt.Fprintf(output, "%s WARN LOG_REDIS_URL 을 쓸 수 없어 로그를 Redis 로 보내지 않는다: %s(redis://host 또는 redis://host:port 만 쓴다)\n",
			time.Now().Format("2006/01/02 15:04:05.000000"), problem)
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

// Write 는 줄을 출력에 그대로 쓰고, 보낼 곳이 있으면 스트림의 줄을 큐에 넣는다 — 기다리지 않는다. 수준 낱말이 없는 줄은 info.
func (writer *Writer) Write(chunk []byte) (int, error) {
	return writer.write(chunk, "info")
}

// LevelForUnleveled 는 같은 출력 · 같은 큐에 쓰되, 수준 낱말이 없는 줄을 level 로 보내는 io.Writer(net/http 의 ErrorLog 처럼 줄을 바꿀 수 없는 곳).
func (writer *Writer) LevelForUnleveled(level string) io.Writer {
	return unleveledWriter{writer: writer, level: level}
}

type unleveledWriter struct {
	writer *Writer
	level  string
}

func (unleveled unleveledWriter) Write(chunk []byte) (int, error) {
	return unleveled.writer.write(chunk, unleveled.level)
}

func (writer *Writer) write(chunk []byte, unleveledLevel string) (int, error) {
	written, err := writer.output.Write(chunk)
	if writer.entries != nil {
		entry := writer.streamEntryOf(string(chunk), unleveledLevel)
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

func (writer *Writer) streamEntryOf(outputLine string, unleveledLevel string) streamEntry {
	parts := outputLinePattern.FindStringSubmatch(strings.TrimSuffix(outputLine, "\n"))
	level, known := levels[parts[1]]
	if !known {
		level = unleveledLevel
	}
	requestID, message := parts[2], parts[3]
	if len(requestID) > observeRequestIDMaxLength {
		requestID, message = noRequestID, requestID+":"+message
	}
	if requestID == "" {
		requestID = noRequestID
	}
	return streamEntry{level: level, line: requestID + ":" + writer.serverName + ":" + message}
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
	// XADD 의 정상 응답은 bulk string(항목 ID — 첫 바이트 '$')뿐이다. 오류(-ERR) · Redis 가 아닌 서비스의 답은 실패로 센다.
	if !strings.HasPrefix(reply, "$") {
		return errors.New("not an XADD reply: " + strings.TrimSpace(reply))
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

// redisAddress 는 LOG_REDIS_URL 의 host:port(포트가 없으면 6379 · 있으면 1 ~ 65535 의 숫자만 — `host:` 처럼 칸만 빈 포트는 쓸 수 없는 꼴)와, 쓸 수 없는 꼴이면 그 까닭의 종류(주소의 글자는 담지 않는다).
// 쓰는 꼴은 redis://host · redis://host:port 뿐 — 인증 · TLS · DB 번호 · 옵션을 말없이 버리고 보내면 끝없이 실패하거나 다른 곳에 넣는다.
// 빈 값은 ("", "") — 보내지 않고 알리지도 않는다.
func redisAddress(rawURL string) (address string, problem string) {
	if rawURL == "" {
		return "", ""
	}
	parsed, err := url.Parse(rawURL)
	switch {
	case err != nil:
		return "", "읽을 수 없는 주소"
	case parsed.Scheme != "redis":
		return "", "스킴이 redis:// 가 아니다(스킴 없음 · rediss:// 의 TLS 는 쓰지 않는다)"
	case parsed.User != nil:
		return "", "사용자 · 비밀번호가 든 주소(인증은 쓰지 않는다)"
	case parsed.Path != "" && parsed.Path != "/":
		return "", "DB 번호(경로)가 든 주소(DB 0 만 쓴다)"
	case parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Opaque != "":
		return "", "옵션(쿼리 · 조각)이 든 주소"
	case parsed.Hostname() == "":
		return "", "호스트가 없는 주소"
	}
	port := parsed.Port()
	if port == "" {
		if strings.HasSuffix(parsed.Host, ":") {
			return "", "포트 칸이 빈 주소"
		}
		port = defaultRedisPort
	}
	if number, err := strconv.Atoi(port); err != nil || number < 1 || number > 65535 {
		return "", "포트가 1 ~ 65535 의 숫자가 아니다"
	}
	return net.JoinHostPort(parsed.Hostname(), port), ""
}
