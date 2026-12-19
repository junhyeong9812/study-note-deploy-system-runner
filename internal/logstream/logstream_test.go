package logstream

import (
	"bytes"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// 보내기의 고루틴이 읽는 값은 테스트 전체에서 한 번만 줄인다 — 테스트 사이에 바꾸면 앞 테스트의 고루틴과 경쟁한다.
const (
	testSendTimeout       = 150 * time.Millisecond
	testPauseAfterFailure = 400 * time.Millisecond
	// quickWrite 는 Write 한 번이 돌아와야 하는 시간 — 보내기의 시간 제한(testSendTimeout)보다 한참 짧다.
	quickWrite = 20 * time.Millisecond
)

func TestMain(m *testing.M) {
	sendTimeout = testSendTimeout
	pauseAfterFailure = testPauseAfterFailure
	os.Exit(m.Run())
}

// observeLinePattern 은 관측 서버의 파서(observe origin/main src/main/kotlin/xyz/junproject/observe/log/LogEntry.kt — LogLineParser.shape)와 같은 정규식.
// 맞지 않는 줄은 관측 서버가 서비스 "unknown" · 요청 ID "" · 원문을 내용으로 받는다.
var observeLinePattern = regexp.MustCompile(`(?s)^([A-Za-z0-9_.-]{1,80}):([a-z0-9-]{1,40}):(.*)$`)

type observedEntry struct{ requestID, service, message string }

func observeParse(line string) observedEntry {
	match := observeLinePattern.FindStringSubmatch(line)
	if match == nil {
		return observedEntry{requestID: "", service: "unknown", message: line}
	}
	return observedEntry{requestID: match[1], service: match[2], message: match[3]}
}

const stamp = "2026/12/19 14:36:36.123456 " // log.LstdFlags|log.Lmicroseconds 의 머리

// --- 불변식: 보낸 명령이 계약의 XADD 와 같다 ---

func TestWrite_가짜_Redis_가_받은_바이트가_계약의_XADD_와_같고_한국어의_길이는_바이트_수다(t *testing.T) {
	server := startFakeRedis(t, replyAdded)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	logger := log.New(writer, "", log.LstdFlags|log.Lmicroseconds)

	logger.Printf("ERROR %s:runner:%s", "req-1", "실행 status=runner_error 가")
	writer.Flush(2 * time.Second)

	// 줄 "req-1:practice-runner:실행 status=runner_error 가" = 46 글자 · 52 바이트(한글 셋이 3바이트씩).
	expected := "*10\r\n" +
		"$4\r\nXADD\r\n" + "$4\r\nlogs\r\n" +
		"$6\r\nMAXLEN\r\n" + "$1\r\n~\r\n" + "$5\r\n10000\r\n" + "$1\r\n*\r\n" +
		"$5\r\nlevel\r\n" + "$5\r\nerror\r\n" +
		"$4\r\nline\r\n" + "$52\r\nreq-1:practice-runner:실행 status=runner_error 가\r\n"
	raw := server.receivedRawCommands()
	if len(raw) != 1 {
		t.Fatalf("받은 명령 수 = %d, 1 이어야 한다", len(raw))
	}
	if raw[0] != expected {
		t.Fatalf("받은 바이트가 계약과 다르다\n받음 %q\n기대 %q", raw[0], expected)
	}
}

func TestWrite_LOG_STREAM_과_SERVER_NAME_을_명령과_줄에_싣는다(t *testing.T) {
	server := startFakeRedis(t, replyAdded)
	writer := New(&bytes.Buffer{}, environment(map[string]string{
		"LOG_REDIS_URL": server.url(), "LOG_STREAM": "custom-logs", "SERVER_NAME": "grading-runner",
	}))
	writer.Write([]byte(stamp + "WARN abc:runner:헬스: 이미지 조회 실패\n"))
	writer.Flush(2 * time.Second)

	commands := server.receivedCommands()
	want := []string{"XADD", "custom-logs", "MAXLEN", "~", "10000", "*", "level", "warning", "line", "abc:grading-runner:헬스: 이미지 조회 실패"}
	if len(commands) != 1 || strings.Join(commands[0], "|") != strings.Join(want, "|") {
		t.Fatalf("받은 명령 = %q, 기대 %q", commands, want)
	}
}

// --- 불변식: 줄의 꼴이 규약 `requestId:server-name:message` 이고 관측 서버 파서가 받는다 ---

func TestStreamEntryOf_지금_출력_줄의_꼴마다_수준과_추적_ID_와_서버_이름과_나머지가_나뉜다(t *testing.T) {
	id32 := "3f2a9c0d4b1e8f7a6c5d4e3f2a1b0c9d" // newRequestID 의 꼴(16바이트 hex)
	id80 := strings.Repeat("a", 80)
	id81 := strings.Repeat("b", 81)
	id128 := strings.Repeat("c", 128)
	id129 := strings.Repeat("d", 129)
	long := strings.Repeat("가", (64<<10)/3)
	cases := []struct {
		name       string
		outputLine string
		wantLevel  string
		wantLine   string
		observed   observedEntry // 관측 서버가 그 줄을 어떻게 받는가
	}{
		{"main 뜰 때 INFO", stamp + `INFO 러너가 뜬다 addr=:8080 images=map[python:runner-python:1] runtime="" daily_limit=200` + "\n",
			"info", `-:practice-runner:러너가 뜬다 addr=:8080 images=map[python:runner-python:1] runtime="" daily_limit=200`,
			observedEntry{"-", "practice-runner", `러너가 뜬다 addr=:8080 images=map[python:runner-python:1] runtime="" daily_limit=200`}},
		{"main 뜨지 못함 ERROR", stamp + "ERROR 러너를 띄우지 못했다: RUNNER_STATE_DIR=/state: permission denied\n",
			"error", "-:practice-runner:러너를 띄우지 못했다: RUNNER_STATE_DIR=/state: permission denied",
			observedEntry{"-", "practice-runner", "러너를 띄우지 못했다: RUNNER_STATE_DIR=/state: permission denied"}},
		{"main 신호 INFO", stamp + "INFO terminated — 도는 실행을 멈추고(컨테이너를 지우고) 내린다\n",
			"info", "-:practice-runner:terminated — 도는 실행을 멈추고(컨테이너를 지우고) 내린다",
			observedEntry{"-", "practice-runner", "terminated — 도는 실행을 멈추고(컨테이너를 지우고) 내린다"}},
		{"main 런타임 WARN", stamp + "WARN 엔진의 기본 런타임을 읽지 못했다: context deadline exceeded\n",
			"warning", "-:practice-runner:엔진의 기본 런타임을 읽지 못했다: context deadline exceeded",
			observedEntry{"-", "practice-runner", "엔진의 기본 런타임을 읽지 못했다: context deadline exceeded"}},
		{"httpapi 실행 줄 INFO", stamp + "INFO " + id32 + `:runner:실행 status=passed reason= language=python mode=tests files=1 tests=2 results=2 exit_code=0 duration=1.234s output_bytes_truncated=false detail=""` + "\n",
			"info", id32 + `:practice-runner:실행 status=passed reason= language=python mode=tests files=1 tests=2 results=2 exit_code=0 duration=1.234s output_bytes_truncated=false detail=""`,
			observedEntry{id32, "practice-runner", `실행 status=passed reason= language=python mode=tests files=1 tests=2 results=2 exit_code=0 duration=1.234s output_bytes_truncated=false detail=""`}},
		{"httpapi 실행 줄 ERROR", stamp + "ERROR " + id32 + ":runner:실행 status=runner_error reason=engine_error language=java start: boom\n",
			"error", id32 + ":practice-runner:실행 status=runner_error reason=engine_error language=java start: boom",
			observedEntry{id32, "practice-runner", "실행 status=runner_error reason=engine_error language=java start: boom"}},
		{"httpapi 헬스 WARN 추적 ID 가 - ", stamp + "WARN -:runner:헬스: 컨테이너 목록 실패: dial unix /var/run/docker.sock: connect: no such file or directory\n",
			"warning", "-:practice-runner:헬스: 컨테이너 목록 실패: dial unix /var/run/docker.sock: connect: no such file or directory",
			observedEntry{"-", "practice-runner", "헬스: 컨테이너 목록 실패: dial unix /var/run/docker.sock: connect: no such file or directory"}},
		{"execution 정리 ERROR", stamp + "ERROR 컨테이너를 3번 지우지 못했다(1분마다의 정리가 다시 지운다) container=runner-exec-abc: conflict\n",
			"error", "-:practice-runner:컨테이너를 3번 지우지 못했다(1분마다의 정리가 다시 지운다) container=runner-exec-abc: conflict",
			observedEntry{"-", "practice-runner", "컨테이너를 3번 지우지 못했다(1분마다의 정리가 다시 지운다) container=runner-exec-abc: conflict"}},
		{"execution 정리 INFO", stamp + "INFO 정리: 7분이 넘은 자기 볼륨을 지웠다 volume=runner-vol-abc\n",
			"info", "-:practice-runner:정리: 7분이 넘은 자기 볼륨을 지웠다 volume=runner-vol-abc",
			observedEntry{"-", "practice-runner", "정리: 7분이 넘은 자기 볼륨을 지웠다 volume=runner-vol-abc"}},
		{"usage WARN", stamp + "WARN 하루 수의 파일 /state/usage-2026-12-19 에서 읽을 수 없는 줄 2개를 건너뛰었다(4096바이트 넘음 · 꼴이 틀림 — 그만큼 덜 센다)\n",
			"warning", "-:practice-runner:하루 수의 파일 /state/usage-2026-12-19 에서 읽을 수 없는 줄 2개를 건너뛰었다(4096바이트 넘음 · 꼴이 틀림 — 그만큼 덜 센다)",
			observedEntry{"-", "practice-runner", "하루 수의 파일 /state/usage-2026-12-19 에서 읽을 수 없는 줄 2개를 건너뛰었다(4096바이트 넘음 · 꼴이 틀림 — 그만큼 덜 센다)"}},
		{"수준 낱말이 없는 줄은 info", stamp + "수준 낱말이 없는 줄\n",
			"info", "-:practice-runner:수준 낱말이 없는 줄",
			observedEntry{"-", "practice-runner", "수준 낱말이 없는 줄"}},
		{"소문자 info 는 수준 낱말이 아니다", stamp + "info abc:runner:x\n",
			"info", "-:practice-runner:info abc:runner:x",
			observedEntry{"-", "practice-runner", "info abc:runner:x"}},
		{"시각도 수준도 없고 추적 ID 만", "abc-1:runner:시각도 수준도 없다\n",
			"info", "abc-1:practice-runner:시각도 수준도 없다",
			observedEntry{"abc-1", "practice-runner", "시각도 수준도 없다"}},
		{":runner: 가 맨 앞이 아니면 나머지에 남는다", stamp + "WARN 정리: x:runner:y\n",
			"warning", "-:practice-runner:정리: x:runner:y",
			observedEntry{"-", "practice-runner", "정리: x:runner:y"}},
		{"줄바꿈이 든 줄은 한 항목에 줄바꿈째", stamp + "ERROR req-7:runner:실행 start: 첫 줄\n둘째 줄\n",
			"error", "req-7:practice-runner:실행 start: 첫 줄\n둘째 줄",
			observedEntry{"req-7", "practice-runner", "실행 start: 첫 줄\n둘째 줄"}},
		{"한 번의 Write 에 줄 둘 — 한 항목 · 첫 줄의 수준 · 둘째 줄은 원문", stamp + "INFO a-1:runner:하나\n" + stamp + "ERROR b-2:runner:둘\n",
			"info", "a-1:practice-runner:하나\n" + stamp + "ERROR b-2:runner:둘",
			observedEntry{"a-1", "practice-runner", "하나\n" + stamp + "ERROR b-2:runner:둘"}},
		{"64KB 의 긴 줄은 자르지 않는다", stamp + "ERROR req-9:runner:" + long + "\n",
			"error", "req-9:practice-runner:" + long,
			observedEntry{"req-9", "practice-runner", long}},
		{"빈 줄", "",
			"info", "-:practice-runner:",
			observedEntry{"-", "practice-runner", ""}},
		{"추적 ID 80자 — 관측 서버가 받는 끝", stamp + "INFO " + id80 + ":runner:x\n",
			"info", id80 + ":practice-runner:x",
			observedEntry{id80, "practice-runner", "x"}},
		{"추적 ID 81자 — 러너는 그대로 싣고 관측 서버는 unknown 으로 받는다", stamp + "INFO " + id81 + ":runner:x\n",
			"info", id81 + ":practice-runner:x",
			observedEntry{"", "unknown", id81 + ":practice-runner:x"}},
		{"추적 ID 128자(러너가 받는 끝) — 관측 서버는 unknown", stamp + "INFO " + id128 + ":runner:x\n",
			"info", id128 + ":practice-runner:x",
			observedEntry{"", "unknown", id128 + ":practice-runner:x"}},
		{"추적 ID 129자 — 추적 ID 로 보지 않고 나머지에 남는다", stamp + "INFO " + id129 + ":runner:x\n",
			"info", "-:practice-runner:" + id129 + ":runner:x",
			observedEntry{"-", "practice-runner", id129 + ":runner:x"}},
	}
	writer := &Writer{serverName: defaultServerName}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			entry := writer.streamEntryOf(testCase.outputLine)
			if entry.level != testCase.wantLevel {
				t.Errorf("수준 = %q, 기대 %q", entry.level, testCase.wantLevel)
			}
			if entry.line != testCase.wantLine {
				t.Errorf("줄 =\n%q\n기대\n%q", entry.line, testCase.wantLine)
			}
			if observed := observeParse(entry.line); observed != testCase.observed {
				t.Errorf("관측 서버가 받는 것 = %+v, 기대 %+v", observed, testCase.observed)
			}
		})
	}
}

// --- 불변식: 출력의 `:runner:` 가 스트림에서는 SERVER_NAME 으로 — 이름 칸에서만 바뀐다 ---

func TestStreamEntryOf_서버_이름은_이름_칸에서만_바뀌고_나머지_글자는_같다(t *testing.T) {
	withName := New(&bytes.Buffer{}, environment(map[string]string{"SERVER_NAME": "grading-runner"}))
	withoutName := New(&bytes.Buffer{}, environment(map[string]string{}))
	if withoutName.serverName != "practice-runner" {
		t.Fatalf("SERVER_NAME 이 비면 서버 이름 = %q, practice-runner 이어야 한다", withoutName.serverName)
	}
	cases := []struct{ outputLine, rest string }{
		// rest = 출력 줄에서 시각 · 수준 낱말 · 줄 끝의 줄바꿈을 뗀 것
		{stamp + "INFO id-1:runner:실행 status=passed detail=\"a:runner:b\"\n", "id-1:runner:실행 status=passed detail=\"a:runner:b\""},
		{stamp + "ERROR id-2:runner:a:runner:b\n", "id-2:runner:a:runner:b"},
		{stamp + "WARN -:runner:헬스: 실패\n", "-:runner:헬스: 실패"},
		{"id-3:runner:줄바꿈\n든 줄\n", "id-3:runner:줄바꿈\n든 줄"},
	}
	for _, testCase := range cases {
		line := withName.streamEntryOf(testCase.outputLine).line
		if !strings.HasPrefix(line, strings.SplitN(testCase.rest, ":", 2)[0]+":grading-runner:") {
			t.Errorf("줄 %q 의 이름 칸이 grading-runner 가 아니다", line)
		}
		if restored := strings.Replace(line, ":grading-runner:", ":runner:", 1); restored != testCase.rest {
			t.Errorf("이름 칸 밖의 글자가 바뀌었다\n받음 %q\n원문 %q", restored, testCase.rest)
		}
	}
	// 추적 ID 가 없는 줄은 이름 칸을 더한다 — 나머지는 원문 그대로.
	if line := withName.streamEntryOf(stamp + "INFO 정리: x:runner:y\n").line; line != "-:grading-runner:정리: x:runner:y" {
		t.Errorf("추적 ID 없는 줄 = %q", line)
	}
}

// --- 불변식: 보내기의 실패가 Write 를 막지 않는다 ---

// writeManyQuickly 는 Write 를 count 번 부르고 가장 오래 걸린 한 번을 돌려준다 — 오류가 나오면 떨어진다.
func writeManyQuickly(t *testing.T, writer *Writer, count int) time.Duration {
	t.Helper()
	var slowest time.Duration
	for index := 0; index < count; index++ {
		line := []byte(fmt.Sprintf("%sERROR req-%d:runner:실행 status=runner_error 줄 %d\n", stamp, index, index))
		started := time.Now()
		written, err := writer.Write(line)
		if elapsed := time.Since(started); elapsed > slowest {
			slowest = elapsed
		}
		if err != nil || written != len(line) {
			t.Fatalf("Write = (%d, %v), (%d, nil) 이어야 한다", written, err, len(line))
		}
	}
	return slowest
}

func TestWrite_닫힌_포트여도_큐의_칸보다_많이_불러도_곧_돌아온다(t *testing.T) {
	withQueueCapacity(t, 8)
	output := &bytes.Buffer{}
	writer := New(output, environment(map[string]string{"LOG_REDIS_URL": closedPortURL(t)}))
	if slowest := writeManyQuickly(t, writer, 40); slowest > quickWrite {
		t.Fatalf("가장 느린 Write = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	if lines := strings.Count(output.String(), "\n"); lines != 40 {
		t.Fatalf("출력의 줄 수 = %d, 40 이어야 한다", lines)
	}
	writer.Flush(2 * time.Second)
}

func TestWrite_답하지_않는_서버여도_큐의_칸보다_많이_불러도_곧_돌아오고_큐가_차면_버린다(t *testing.T) {
	withQueueCapacity(t, 8)
	server := startFakeRedis(t, replyNothing)
	output := &bytes.Buffer{}
	writer := New(output, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	if slowest := writeManyQuickly(t, writer, 40); slowest > quickWrite {
		t.Fatalf("가장 느린 Write = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	if lines := strings.Count(output.String(), "\n"); lines != 40 {
		t.Fatalf("출력의 줄 수 = %d, 40 이어야 한다(버린 줄도 출력에는 남는다)", lines)
	}
	// 큐에 들어간 것은 많아야 칸 수 + 보내는 중 하나 — 나머지는 기다리지 않고 버렸다.
	if pending := writer.pending.Load(); pending > 9 {
		t.Fatalf("큐에 남은 줄 = %d, 9 이하여야 한다", pending)
	}
	writer.Flush(2 * time.Second)
}

func TestWrite_읽지_않는_서버에_큰_줄을_보내도_보내기가_시간_제한_안에_포기하고_Write_는_곧_돌아온다(t *testing.T) {
	withQueueCapacity(t, 8)
	server := startFakeRedis(t, readNothing)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	big := stamp + "ERROR big-1:runner:" + strings.Repeat("x", 5<<20) + "\n" // 소켓 버퍼를 넘겨 쓰기가 막히는 크기
	writer.Write([]byte(big))
	waitFor(t, 2*time.Second, "보내기가 읽지 않는 서버에 닿음", func() bool { return server.connectionCount() == 1 })
	if slowest := writeManyQuickly(t, writer, 40); slowest > quickWrite {
		t.Fatalf("보내기가 막힌 동안 가장 느린 Write = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	// 연결 · 쓰기 · 읽기의 기한(sendTimeout 둘)이 지나면 그 줄을 포기하고, 쉬는 동안의 줄은 버린다.
	started := time.Now()
	writer.Flush(5 * time.Second)
	if elapsed := time.Since(started); elapsed > 2*testSendTimeout+300*time.Millisecond {
		t.Fatalf("읽지 않는 서버에 붙잡힌 시간 = %v, %v 안이어야 한다", elapsed, 2*testSendTimeout+300*time.Millisecond)
	}
	if pending := writer.pending.Load(); pending != 0 {
		t.Fatalf("큐에 남은 줄 = %d, 0 이어야 한다", pending)
	}
}

func TestWrite_오류_응답에도_곧_돌아오고_오류를_밖으로_내지_않는다(t *testing.T) {
	withQueueCapacity(t, 8)
	server := startFakeRedis(t, replyError)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	if slowest := writeManyQuickly(t, writer, 40); slowest > quickWrite {
		t.Fatalf("가장 느린 Write = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	writer.Flush(2 * time.Second)
	if count := server.connectionCount(); count != 1 {
		t.Fatalf("오류 응답 뒤 연결 수 = %d, 1 이어야 한다(쉬는 동안 다시 붙지 않는다)", count)
	}
}

func TestWrite_포트가_없는_주소여도_Write_는_곧_돌아오고_출력은_그대로다(t *testing.T) {
	withQueueCapacity(t, 8)
	output := &bytes.Buffer{}
	writer := New(output, environment(map[string]string{"LOG_REDIS_URL": "redis://127.0.0.1"}))
	if slowest := writeManyQuickly(t, writer, 20); slowest > quickWrite {
		t.Fatalf("가장 느린 Write = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	if lines := strings.Count(output.String(), "\n"); lines != 20 {
		t.Fatalf("출력의 줄 수 = %d, 20 이어야 한다", lines)
	}
	writer.Flush(2 * time.Second)
}

// --- 불변식: 실패 뒤 쉬는 동안에는 다시 붙지 않고, 쉼이 끝나면 다시 보낸다 ---

func TestWrite_실패_뒤_쉬는_동안에는_연결하지_않고_쉼이_끝나면_다시_보낸다(t *testing.T) {
	for _, failure := range []struct {
		name      string
		behaviour fakeRedisBehaviour
	}{{"오류 응답", replyError}, {"답하지 않음", replyNothing}} {
		t.Run(failure.name, func(t *testing.T) {
			withQueueCapacity(t, 16)
			server := startFakeRedis(t, failure.behaviour)
			writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))

			writer.Write([]byte(stamp + "ERROR first:runner:처음\n"))
			waitFor(t, 2*time.Second, "첫 보내기가 끝남", func() bool { return writer.pending.Load() == 0 })
			failedAt := time.Now() // 실패가 끝난 뒤 — 쉼은 이보다 앞서 시작했다

			for index := 0; index < 5; index++ {
				writer.Write([]byte(fmt.Sprintf("%sERROR during-%d:runner:쉬는 동안\n", stamp, index)))
			}
			waitFor(t, 2*time.Second, "쉬는 동안의 줄을 버림", func() bool { return writer.pending.Load() == 0 })
			if time.Since(failedAt) >= testPauseAfterFailure {
				t.Fatalf("쉬는 동안의 줄을 처리하기 전에 쉼이 끝났다 — 이 기계에서 쉼 %v 가 짧다", testPauseAfterFailure)
			}
			if count := server.connectionCount(); count != 1 {
				t.Fatalf("쉬는 동안 연결 수 = %d, 1 이어야 한다", count)
			}

			server.setBehaviour(replyAdded)
			waitFor(t, 3*time.Second, "쉼이 끝난 뒤 다시 연결", func() bool {
				writer.Write([]byte(stamp + "INFO after:runner:쉼 뒤\n"))
				time.Sleep(10 * time.Millisecond)
				return server.connectionCount() >= 2
			})
			server.mutex.Lock()
			gap := server.connectionTimes[1].Sub(server.connectionTimes[0])
			server.mutex.Unlock()
			if gap < testPauseAfterFailure {
				t.Fatalf("다시 연결하기까지 %v, 쉼 %v 보다 짧다", gap, testPauseAfterFailure)
			}
			writer.Flush(2 * time.Second)
			commands := server.receivedCommands()
			last := commands[len(commands)-1]
			if last[len(last)-1] != "after:practice-runner:쉼 뒤" {
				t.Fatalf("쉼 뒤 마지막으로 받은 줄 = %q", last[len(last)-1])
			}
			for _, command := range commands {
				if strings.HasPrefix(command[len(command)-1], "during-") {
					t.Fatalf("쉬는 동안의 줄이 보내졌다: %q", command[len(command)-1])
				}
			}
		})
	}
}

// --- 불변식: 주소가 비면 보내지 않고 지금과 같다 ---

func TestNew_LOG_REDIS_URL_이_비었거나_읽을_수_없으면_보내지_않고_출력만_쓴다(t *testing.T) {
	for _, rawURL := range []string{"", "%zz"} {
		output := &bytes.Buffer{}
		writer := New(output, environment(map[string]string{"LOG_REDIS_URL": rawURL, "SERVER_NAME": "x"}))
		if writer.entries != nil {
			t.Fatalf("LOG_REDIS_URL=%q 인데 보내기의 큐가 생겼다", rawURL)
		}
		line := stamp + "INFO id:runner:그대로\n"
		written, err := writer.Write([]byte(line))
		if err != nil || written != len(line) || output.String() != line {
			t.Fatalf("Write = (%d, %v) 출력 %q", written, err, output.String())
		}
		started := time.Now()
		writer.Flush(time.Hour)
		if elapsed := time.Since(started); elapsed > 50*time.Millisecond {
			t.Fatalf("보낼 곳이 없는데 Flush 가 %v 기다렸다", elapsed)
		}
	}
}

func TestRedisAddress_redis_URL_에서_host_port_를_읽는다(t *testing.T) {
	cases := map[string]string{
		"redis://127.0.0.1:6379":    "127.0.0.1:6379",
		"redis://redis-host:6380/0": "redis-host:6380",
		"":                          "",
		"%zz":                       "",
	}
	for rawURL, want := range cases {
		if got := redisAddress(rawURL); got != want {
			t.Errorf("redisAddress(%q) = %q, 기대 %q", rawURL, got, want)
		}
	}
}

// --- 불변식: 여러 고루틴이 함께 남겨도 섞이거나 빠지지 않고, 실패 중에 서로를 줄 세우지 않는다 ---

func TestWrite_여러_고루틴이_함께_남겨도_줄이_섞이거나_빠지거나_두_번_가지_않는다(t *testing.T) {
	withQueueCapacity(t, 1024)
	server := startFakeRedis(t, replyAdded)
	output := &bytes.Buffer{}
	writer := New(output, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	logger := log.New(writer, "", log.LstdFlags|log.Lmicroseconds)
	const goroutines, perGoroutine = 16, 50

	var group sync.WaitGroup
	for routine := 0; routine < goroutines; routine++ {
		group.Add(1)
		go func(routine int) {
			defer group.Done()
			for index := 0; index < perGoroutine; index++ {
				logger.Printf("INFO g%02d-%03d:runner:메시지 %d %d", routine, index, routine, index)
			}
		}(routine)
	}
	group.Wait()
	writer.Flush(10 * time.Second)

	var expected []string
	for routine := 0; routine < goroutines; routine++ {
		for index := 0; index < perGoroutine; index++ {
			expected = append(expected, fmt.Sprintf("g%02d-%03d:practice-runner:메시지 %d %d", routine, index, routine, index))
		}
	}
	var received []string
	for _, command := range server.receivedCommands() {
		received = append(received, command[len(command)-1])
	}
	sort.Strings(expected)
	sort.Strings(received)
	if strings.Join(received, "\n") != strings.Join(expected, "\n") {
		t.Fatalf("받은 줄 %d 개가 기대한 %d 개와 다르다(섞임 · 빠짐 · 두 번)", len(received), len(expected))
	}
	outputLine := regexp.MustCompile(`^\d{4}/\d{2}/\d{2} \d{2}:\d{2}:\d{2}\.\d{6} INFO g\d{2}-\d{3}:runner:메시지 \d+ \d+$`)
	outputLines := strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n")
	if len(outputLines) != goroutines*perGoroutine {
		t.Fatalf("출력의 줄 수 = %d", len(outputLines))
	}
	for _, line := range outputLines {
		if !outputLine.MatchString(line) {
			t.Fatalf("출력의 줄이 섞였다: %q", line)
		}
	}
}

func TestWrite_답하지_않는_서버여도_여러_고루틴이_서로를_오래_기다리게_하지_않는다(t *testing.T) {
	withQueueCapacity(t, 8)
	server := startFakeRedis(t, replyNothing)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	logger := log.New(writer, "", log.LstdFlags|log.Lmicroseconds)

	var group sync.WaitGroup
	var mutex sync.Mutex
	var slowest time.Duration
	for routine := 0; routine < 16; routine++ {
		group.Add(1)
		go func(routine int) {
			defer group.Done()
			for index := 0; index < 20; index++ {
				started := time.Now()
				logger.Printf("ERROR g%02d-%03d:runner:실패 중", routine, index)
				elapsed := time.Since(started)
				mutex.Lock()
				if elapsed > slowest {
					slowest = elapsed
				}
				mutex.Unlock()
			}
		}(routine)
	}
	group.Wait()
	if slowest > quickWrite {
		t.Fatalf("가장 느린 로그 호출 = %v, %v 안이어야 한다", slowest, quickWrite)
	}
	writer.Flush(2 * time.Second)
}

// --- 불변식: 출력에 쓰는 바이트는 보내기를 켜도 1바이트도 바뀌지 않는다 ---

func TestWrite_출력의_바이트는_보내기를_켜도_그대로다(t *testing.T) {
	chunks := [][]byte{
		[]byte(stamp + "INFO id-1:runner:실행 status=passed\n"),
		[]byte(stamp + "ERROR 정리: 컨테이너 목록을 읽지 못했다: boom\n"),
		[]byte("줄바꿈이 없는 조각"),
		{},
		[]byte("\xff\xfe 깨진 UTF-8\r\n"),
		[]byte(stamp + "WARN -:runner:첫 줄\n둘째 줄\n"),
		[]byte(strings.Repeat("긴", 40<<10) + "\n"),
	}
	var expected bytes.Buffer
	for _, chunk := range chunks {
		expected.Write(chunk)
	}
	setups := map[string]func(t *testing.T) string{
		"보내지 않음":            func(t *testing.T) string { return "" },
		"받는 서버":             func(t *testing.T) string { return startFakeRedis(t, replyAdded).url() },
		"닫힌 포트":             closedPortURL,
		"답하지 않는 서버 · 큐 한 칸": func(t *testing.T) string { withQueueCapacity(t, 1); return startFakeRedis(t, replyNothing).url() },
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			output := &bytes.Buffer{}
			writer := New(output, environment(map[string]string{"LOG_REDIS_URL": setup(t)}))
			for _, chunk := range chunks {
				written, err := writer.Write(chunk)
				if err != nil || written != len(chunk) {
					t.Fatalf("Write = (%d, %v), (%d, nil) 이어야 한다", written, err, len(chunk))
				}
			}
			if !bytes.Equal(output.Bytes(), expected.Bytes()) {
				t.Fatalf("출력의 바이트가 바뀌었다: %d 바이트, 기대 %d 바이트", output.Len(), expected.Len())
			}
			writer.Flush(2 * time.Second)
		})
	}
}

type failingOutput struct{}

var errOutputFailed = errors.New("output failed")

func (failingOutput) Write(chunk []byte) (int, error) { return 3, errOutputFailed }

func TestWrite_출력의_결과를_그대로_돌려준다(t *testing.T) {
	server := startFakeRedis(t, replyAdded)
	writer := New(failingOutput{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	written, err := writer.Write([]byte("0123456789\n"))
	if written != 3 || !errors.Is(err, errOutputFailed) {
		t.Fatalf("Write = (%d, %v), 출력의 (3, %v) 이어야 한다", written, err, errOutputFailed)
	}
	writer.Flush(2 * time.Second)
}

// --- Flush: 내려갈 때 큐의 줄을 기한 안에 보내고, 기한을 넘겨 붙잡지 않는다 ---

func TestFlush_큐에_남은_줄을_기한_안에_보낸다(t *testing.T) {
	withQueueCapacity(t, 64)
	server := startFakeRedis(t, replyAdded)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	for index := 0; index < 50; index++ {
		writer.Write([]byte(fmt.Sprintf("%sINFO flush-%d:runner:내려가기 전\n", stamp, index)))
	}
	writer.Flush(5 * time.Second)
	if count := len(server.receivedCommands()); count != 50 {
		t.Fatalf("Flush 가 돌아온 때 받은 줄 = %d, 50 이어야 한다", count)
	}
}

func TestFlush_Redis_가_답하지_않아도_기한을_넘겨_붙잡지_않는다(t *testing.T) {
	withQueueCapacity(t, 64)
	server := startFakeRedis(t, replyNothing)
	writer := New(&bytes.Buffer{}, environment(map[string]string{"LOG_REDIS_URL": server.url()}))
	for index := 0; index < 50; index++ {
		writer.Write([]byte(fmt.Sprintf("%sINFO flush-%d:runner:내려가기 전\n", stamp, index)))
	}
	const flushTimeout = 50 * time.Millisecond
	started := time.Now()
	writer.Flush(flushTimeout)
	elapsed := time.Since(started)
	if elapsed > flushTimeout+40*time.Millisecond {
		t.Fatalf("Flush(%v) 가 %v 붙잡았다", flushTimeout, elapsed)
	}
	if writer.pending.Load() == 0 {
		t.Fatal("기한 안에 큐가 비었다 — 이 테스트는 기한에서 돌아오는 것을 보지 못했다")
	}
	writer.Flush(2 * time.Second)
}
