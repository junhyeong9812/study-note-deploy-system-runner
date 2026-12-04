package usage

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var discardLogger = log.New(io.Discard, "", 0)

// 명세 §17 "어제 파일이 깨져도 뜬다": 지나치게 긴 줄 · 꼴이 틀린 줄은 WARN 한 줄 뒤 건너뛰고 나머지 줄은 센다(오늘 · 어제 파일 모두).
// 어제 파일을 읽지 못하면(폴더라 읽기가 실패) WARN 한 줄 뒤 건너뛴다 — 오늘의 수는 그대로.
func TestOpen_하루_파일의_긴_줄과_읽지_못한_어제_파일은_WARN_뒤_건너뛴다(t *testing.T) {
	year, month, day := time.Now().Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	c := &clock{moment: midnight.Add(10 * time.Minute)} // 오늘 00:10
	today := c.moment.Format("2006-01-02")
	yesterday := midnight.Add(-time.Hour).Format("2006-01-02")
	at := func(moment time.Time) int64 { return moment.Unix() }
	long := strings.Repeat("x", 70000)

	t.Run("긴 줄", func(t *testing.T) {
		directory := t.TempDir()
		write := func(day, content string) {
			if err := os.WriteFile(filepath.Join(directory, "usage-"+day+".log"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(today, fmt.Sprintf("start %d\n%s\nend %d passed\nstart oops\n", at(midnight.Add(5*time.Minute)), long, at(midnight.Add(6*time.Minute))))
		write(yesterday, fmt.Sprintf("%s\nstart %d\nend %d failed", strings.Repeat("\x00", 70000), at(midnight.Add(-20*time.Minute)), at(midnight.Add(-19*time.Minute))))
		var logged strings.Builder
		counter, err := Open(directory, 0, c.now, log.New(&logged, "", 0))
		if err != nil {
			t.Fatalf("긴 줄이 있는 하루 파일로 열지 못했다: %v", err)
		}
		snapshot, err := counter.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		expectWindow(t, "today", snapshot.Today, 1, map[string]int{"passed": 1})
		expectWindow(t, "last_hour", snapshot.LastHour, 2, map[string]int{"passed": 1, "failed": 1})
		if got := countLinesAtLevel(logged.String(), "WARN"); got != 2 {
			t.Fatalf("WARN 줄 = %d, want 2(파일마다 한 줄):\n%s", got, logged.String())
		}
	})

	t.Run("읽지 못한 어제 파일", func(t *testing.T) {
		directory := t.TempDir()
		if err := os.Mkdir(filepath.Join(directory, "usage-"+yesterday+".log"), 0o700); err != nil { // 열리지만 읽기가 실패한다
			t.Fatal(err)
		}
		var logged strings.Builder
		counter, err := Open(directory, 0, c.now, log.New(&logged, "", 0))
		if err != nil {
			t.Fatalf("어제 파일을 읽지 못해 열지 못했다: %v", err)
		}
		if err := counter.Start(); err != nil {
			t.Fatal(err)
		}
		snapshot, err := counter.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		expectWindow(t, "today", snapshot.Today, 1, map[string]int{})
		if got := countLinesAtLevel(logged.String(), "WARN"); got != 1 {
			t.Fatalf("WARN 줄 = %d, want 1:\n%s", got, logged.String())
		}
	})
}

// 명세 §18 "하루 파일의 끝이 줄바꿈 없이 깨져 있으면 다음에 쓰는 줄이 이어 붙어 함께 버려진다":
// 끝이 줄바꿈 없는 `start 17` 인 파일에 실행 하나를 덧붙이고 다시 읽으면 새 줄이 세어진다(깨진 끝의 `start 17` 도 줄로 읽힌다).
func TestStart_하루_파일의_끝이_줄바꿈이_아니어도_덧붙인_줄은_세어진다(t *testing.T) {
	c := &clock{moment: time.Now()}
	directory := t.TempDir()
	path := filepath.Join(directory, "usage-"+c.moment.Format("2006-01-02")+".log")
	if err := os.WriteFile(path, []byte("start 17"), 0o600); err != nil {
		t.Fatal(err)
	}
	counter, err := Open(directory, 0, c.now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	if err := counter.Start(); err != nil {
		t.Fatal(err)
	}
	counter.lockFile.Close() // 같은 폴더를 다시 연다
	reopened, err := Open(directory, 0, c.now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	events, err := reopened.readEvents(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || !events[1].started || events[1].at.Unix() != c.moment.Unix() {
		content, _ := os.ReadFile(path)
		t.Fatalf("다시 읽은 줄 = %+v, want start 17 · start %d\n파일:\n%q", events, c.moment.Unix(), content)
	}
}

// countLinesAtLevel 은 수준 칸(줄의 첫 낱말 — 테스트의 로거는 머리말 · 시각 없이 `WARN …` 으로 찍는다)이 level 인 줄을 센다.
// 낱말을 본문 전체에서 세면 줄에 실린 경로(t.TempDir() 는 테스트 이름을 담는다)의 같은 낱말까지 세어진다.
func countLinesAtLevel(logged, level string) int {
	count := 0
	for _, line := range strings.Split(logged, "\n") {
		if strings.HasPrefix(line, level+" ") {
			count++
		}
	}
	return count
}

// clock 은 테스트가 옮기는 시계.
type clock struct{ moment time.Time }

func (c *clock) now() time.Time { return c.moment }

func expectWindow(t *testing.T, label string, got Window, total int, byStatus map[string]int) {
	t.Helper()
	if got.Total != total || !reflect.DeepEqual(got.ByStatus, byStatus) {
		t.Fatalf("%s = %+v, want total %d · %v", label, got, total, byStatus)
	}
}

// 명세 §16 "최근 한 시간은 자정을 넘어도 맞다(어제 파일의 끝부분을 함께 읽는다)".
// 어제 23:40 의 실행은 오늘 00:10 의 last_hour 에 든다(today 에는 들지 않는다). 00:50 에는 한 시간이 지나 빠진다.
// 러너가 자정을 넘어 도는 경우와, 자정 뒤에 다시 뜬 경우(어제 파일을 처음 읽는다) 모두.
func TestSnapshot_최근_한_시간은_자정을_넘어도_어제_끝의_실행을_센다(t *testing.T) {
	year, month, day := time.Now().Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	directory := t.TempDir()
	c := &clock{moment: midnight.Add(-20 * time.Minute)} // 어제 23:40

	counter, err := Open(directory, 0, c.now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	if err := counter.Start(); err != nil {
		t.Fatal(err)
	}
	if err := counter.Finish("passed"); err != nil {
		t.Fatal(err)
	}

	c.moment = midnight.Add(10 * time.Minute) // 오늘 00:10 — 같은 러너가 자정을 넘어 돈다
	if err := counter.Start(); err != nil {
		t.Fatal(err)
	}
	if err := counter.Finish("failed"); err != nil {
		t.Fatal(err)
	}
	snapshot, err := counter.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	expectWindow(t, "00:10 의 today", snapshot.Today, 1, map[string]int{"failed": 1})
	expectWindow(t, "00:10 의 last_hour", snapshot.LastHour, 2, map[string]int{"passed": 1, "failed": 1})

	// 자정 뒤에 다시 뜬 러너 — 잠금을 풀고 같은 폴더를 새로 연다.
	counter.lockFile.Close()
	restarted, err := Open(directory, 0, c.now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = restarted.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	expectWindow(t, "다시 뜬 뒤 00:10 의 today", snapshot.Today, 1, map[string]int{"failed": 1})
	expectWindow(t, "다시 뜬 뒤 00:10 의 last_hour", snapshot.LastHour, 2, map[string]int{"passed": 1, "failed": 1})

	c.moment = midnight.Add(50 * time.Minute) // 00:50 — 어제 23:40 은 70분 전
	snapshot, err = restarted.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	expectWindow(t, "00:50 의 last_hour", snapshot.LastHour, 1, map[string]int{"failed": 1})
}

// 하루 상한은 오늘의 것만 센다 — 어제 끝부분을 읽어도 오늘의 수에 섞이지 않는다.
func TestLimitReached_어제_끝의_실행은_오늘의_상한에_세지_않는다(t *testing.T) {
	year, month, day := time.Now().Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
	c := &clock{moment: midnight.Add(-5 * time.Minute)}
	counter, err := Open(t.TempDir(), 1, c.now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	if err := counter.Start(); err != nil {
		t.Fatal(err)
	}
	c.moment = midnight.Add(5 * time.Minute)
	reached, err := counter.LimitReached()
	if err != nil || reached {
		t.Fatalf("자정 뒤 LimitReached = %v, %v — 어제의 실행이 오늘의 상한에 세졌다", reached, err)
	}
}

// 명세 §16 "상태 폴더에 쓸 수 없으면 뜨지 않는다" — 잠금 파일이 이미 있어(전에 쓰던 폴더) 잠금은 잡히는 경우에도.
func TestOpen_쓸_수_없는_상태_폴더는_잠금_파일이_있어도_열지_못한다(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root 는 권한과 무관하게 쓸 수 있다")
	}
	directory := t.TempDir()
	first, err := Open(directory, 0, time.Now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	first.lockFile.Close()
	if err := os.Chmod(directory, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(directory, 0o755) })
	if _, err := Open(directory, 0, time.Now, discardLogger); err == nil || !strings.Contains(err.Error(), directory) {
		t.Fatalf("쓸 수 없는 상태 폴더를 열었다(또는 까닭에 경로가 없다): %v", err)
	}
}

// 명세 §16 "같은 폴더를 쓰는 둘째 러너는 뜨지 않는다" — 잠금을 쥔 동안 같은 폴더의 둘째 Open 은 오류.
func TestOpen_잠긴_상태_폴더는_열지_못한다(t *testing.T) {
	directory := t.TempDir()
	first, err := Open(directory, 0, time.Now, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(directory, 0, time.Now, discardLogger); err == nil {
		t.Fatal("잠긴 상태 폴더를 둘째가 열었다")
	}
	first.lockFile.Close()
	if _, err := Open(directory, 0, time.Now, discardLogger); err != nil {
		t.Fatalf("잠금이 풀린 뒤에도 열지 못했다: %v", err)
	}
}
