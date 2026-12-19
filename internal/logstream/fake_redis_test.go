package logstream

// 테스트 받침: 테스트 안에서 여는 가짜 Redis(TCP). 받은 명령의 바이트와 칸, 받은 연결의 수와 시각을 적는다.

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRedisBehaviour int

const (
	replyAdded    fakeRedisBehaviour = iota // 명령을 다 읽고 항목 ID 로 답한다
	replyError                              // 명령을 다 읽고 -ERR 로 답한다
	replyNothing                            // 명령을 다 읽지만 답하지 않는다
	replyNotRedis                           // 명령을 다 읽고 Redis 가 아닌 서비스처럼 답한다(HTTP)
	readNothing                             // 연결만 받고 읽지 않는다
)

type fakeRedis struct {
	listener net.Listener

	mutex           sync.Mutex
	behaviour       fakeRedisBehaviour
	connectionTimes []time.Time
	rawCommands     []string
	commands        [][]string
	replyTimes      []time.Time
	heldConnections []net.Conn
}

func startFakeRedis(t *testing.T, behaviour fakeRedisBehaviour) *fakeRedis {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("가짜 Redis 를 열지 못했다: %v", err)
	}
	server := &fakeRedis{listener: listener, behaviour: behaviour}
	t.Cleanup(func() {
		listener.Close()
		server.mutex.Lock()
		defer server.mutex.Unlock()
		for _, connection := range server.heldConnections {
			connection.Close()
		}
	})
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(connection)
		}
	}()
	return server
}

func (server *fakeRedis) url() string { return "redis://" + server.listener.Addr().String() }

func (server *fakeRedis) setBehaviour(behaviour fakeRedisBehaviour) {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	server.behaviour = behaviour
}

func (server *fakeRedis) serve(connection net.Conn) {
	server.mutex.Lock()
	server.connectionTimes = append(server.connectionTimes, time.Now())
	behaviour := server.behaviour
	server.heldConnections = append(server.heldConnections, connection)
	server.mutex.Unlock()
	if behaviour == readNothing {
		return // 닫지도 읽지도 않는다(Cleanup 이 닫는다)
	}
	raw, arguments, err := readRespCommand(bufio.NewReader(connection))
	if err != nil {
		connection.Close()
		return
	}
	server.mutex.Lock()
	server.rawCommands = append(server.rawCommands, raw)
	server.commands = append(server.commands, arguments)
	server.mutex.Unlock()
	switch behaviour {
	case replyAdded:
		io.WriteString(connection, "$15\r\n1700000000000-0\r\n")
		connection.Close()
	case replyError:
		io.WriteString(connection, "-ERR fake failure\r\n")
		server.mutex.Lock()
		server.replyTimes = append(server.replyTimes, time.Now())
		server.mutex.Unlock()
		connection.Close()
	case replyNotRedis:
		io.WriteString(connection, "HTTP/1.1 400 Bad Request\r\n\r\n")
		connection.Close()
	case replyNothing:
		io.Copy(io.Discard, connection) // 보내는 쪽이 닫을 때까지 답하지 않는다
		connection.Close()
	}
}

func (server *fakeRedis) connectionCount() int {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return len(server.connectionTimes)
}

func (server *fakeRedis) receivedCommands() [][]string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return append([][]string(nil), server.commands...)
}

func (server *fakeRedis) receivedRawCommands() []string {
	server.mutex.Lock()
	defer server.mutex.Unlock()
	return append([]string(nil), server.rawCommands...)
}

// readRespCommand 는 RESP 배열 하나를 읽는다 — `$<길이>` 를 바이트 수로 믿고 그만큼 읽은 뒤 CRLF 가 오는지 본다(길이가 틀리면 오류).
func readRespCommand(reader *bufio.Reader) (string, []string, error) {
	var raw strings.Builder
	header, err := reader.ReadString('\n')
	if err != nil {
		return "", nil, err
	}
	raw.WriteString(header)
	if !strings.HasPrefix(header, "*") || !strings.HasSuffix(header, "\r\n") {
		return "", nil, fmt.Errorf("배열이 아니다: %q", header)
	}
	count, err := strconv.Atoi(strings.TrimSuffix(header[1:], "\r\n"))
	if err != nil {
		return "", nil, err
	}
	arguments := make([]string, 0, count)
	for index := 0; index < count; index++ {
		lengthLine, err := reader.ReadString('\n')
		if err != nil {
			return "", nil, err
		}
		raw.WriteString(lengthLine)
		if !strings.HasPrefix(lengthLine, "$") || !strings.HasSuffix(lengthLine, "\r\n") {
			return "", nil, fmt.Errorf("벌크 문자열이 아니다: %q", lengthLine)
		}
		length, err := strconv.Atoi(strings.TrimSuffix(lengthLine[1:], "\r\n"))
		if err != nil {
			return "", nil, err
		}
		body := make([]byte, length+2)
		if _, err := io.ReadFull(reader, body); err != nil {
			return "", nil, err
		}
		raw.Write(body)
		if string(body[length:]) != "\r\n" {
			return "", nil, fmt.Errorf("길이 %d 뒤에 CRLF 가 없다", length)
		}
		arguments = append(arguments, string(body[:length]))
	}
	return raw.String(), arguments, nil
}

// waitFor 는 조건이 참이 될 때까지 기다린다(sleep 으로 때우지 않고 조건을 본다).
func waitFor(t *testing.T, timeout time.Duration, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("%v 안에 일어나지 않았다: %s", timeout, what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func environment(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

// closedPortURL 은 열었다 닫은 포트 — 연결이 거절된다.
func closedPortURL(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	return "redis://" + address
}

// withQueueCapacity 는 New 앞에서 큐의 칸을 바꾸고 테스트가 끝나면 되돌린다(queueCapacity 는 New 만 읽는다).
func withQueueCapacity(t *testing.T, capacity int) {
	t.Helper()
	previous := queueCapacity
	queueCapacity = capacity
	t.Cleanup(func() { queueCapacity = previous })
}
