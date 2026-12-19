package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"runner/internal/execution"
	"runner/internal/logstream"
)

// 명세 §17 "내려갈 때의 뒷정리": 지우기 한 번의 기한 × 다시 하는 횟수(와 끊길 때 돌던 엔진 호출 하나)가 내려가는 기한 안에 들고,
// 내려가는 기한이 compose 의 stop_grace_period(그 뒤에 Docker 가 SIGKILL 한다) 안에 든다.
func TestShutdownTimeout_뒷정리의_가장_긴_시간과_stop_grace_period_사이에_든다(t *testing.T) {
	if shutdownTimeout <= execution.LongestWindDown {
		t.Fatalf("내려가는 기한 %v 가 뒷정리의 가장 긴 시간 %v 보다 길지 않다", shutdownTimeout, execution.LongestWindDown)
	}
	compose, err := os.ReadFile("../../docker-compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^\s*stop_grace_period:\s*([0-9a-z]+)`).FindSubmatch(compose)
	if match == nil {
		t.Fatal("docker-compose.yml 에 stop_grace_period 가 없다")
	}
	grace, err := time.ParseDuration(string(match[1]))
	if err != nil {
		t.Fatalf("stop_grace_period %q: %v", match[1], err)
	}
	// 내려가는 데 걸리는 가장 긴 시간 = 뒷정리를 기다리는 기한 + 끝나기 전 로그 줄을 보내는 기한.
	if longest := shutdownTimeout + logFlushTimeout; grace <= longest {
		t.Fatalf("stop_grace_period %v 가 내려가는 가장 긴 시간 %v(%v + 로그 %v)보다 길지 않다 — Docker 가 뒷정리 중에 SIGKILL 한다", grace, longest, shutdownTimeout, logFlushTimeout)
	}
}

type lockedBuffer struct {
	mutex  sync.Mutex
	buffer bytes.Buffer
}

func (locked *lockedBuffer) Write(chunk []byte) (int, error) {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	return locked.buffer.Write(chunk)
}

func (locked *lockedBuffer) String() string {
	locked.mutex.Lock()
	defer locked.mutex.Unlock()
	return locked.buffer.String()
}

// net/http 가 스스로 남기는 줄(처리기의 패닉)도 출력에 남고, 같은 줄이 스트림에 error 로 간다 — main 이 쓰는 newHTTPServer 의 조립 그대로.
func TestNewHTTPServer_net_http_가_남기는_줄도_출력과_스트림에_간다(t *testing.T) {
	redisListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer redisListener.Close()
	received := make(chan string, 1)
	go func() {
		connection, err := redisListener.Accept()
		if err != nil {
			return
		}
		defer connection.Close()
		// 답하지 않고 읽기만 한다 — 보내는 쪽이 시간 제한(0.3초)으로 닫으면 받은 바이트 전부가 나온다.
		_ = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
		bytesRead, _ := io.ReadAll(connection)
		received <- string(bytesRead)
	}()

	output := &lockedBuffer{}
	logOutput := logstream.New(output, func(name string) string {
		return map[string]string{"LOG_REDIS_URL": "redis://" + redisListener.Addr().String()}[name]
	})
	panicking := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("처리기의 패닉 표지") })
	httpServer := newHTTPServer("127.0.0.1:0", panicking, context.Background(), logOutput)
	serverListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = httpServer.Serve(serverListener) }()
	defer httpServer.Close()

	if response, err := http.Get("http://" + serverListener.Addr().String() + "/"); err == nil {
		response.Body.Close()
	}

	var command string
	select {
	case command = <-received:
	case <-time.After(5 * time.Second):
		t.Fatal("5초 안에 스트림으로 보낸 명령이 없다")
	}
	if !strings.Contains(command, "$5\r\nlevel\r\n$5\r\nerror\r\n$4\r\nline\r\n") {
		t.Errorf("수준이 error 가 아니다: %q", command)
	}
	if !strings.Contains(command, "-:practice-runner:http: panic serving ") || !strings.Contains(command, "처리기의 패닉 표지") {
		t.Errorf("스트림의 줄이 -:practice-runner:http: panic serving … 이 아니다: %q", command)
	}
	// 출력의 꼴은 ErrorLog 가 없을 때의 표준 logger 와 같다(시각에 마이크로초 없음 · 수준 낱말 없음).
	outputLine := regexp.MustCompile(`(?m)^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2} http: panic serving 127\.0\.0\.1:\d+: 처리기의 패닉 표지$`)
	if !outputLine.MatchString(output.String()) {
		t.Errorf("출력에 net/http 의 줄이 그 꼴로 없다: %q", output.String())
	}
}
