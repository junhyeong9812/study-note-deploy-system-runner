// Package usage 는 실행 수(컨테이너까지 간 요청)를 센다 — 하루 상한(RUNNER_DAILY_LIMIT)과 GET /usage(명세 §14 · §15).
// 하루는 러너의 지역 시각이다. 수는 RUNNER_STATE_DIR 의 하루 파일(`usage-YYYY-MM-DD.log`)에 남아 다시 떠도 이어진다.
// 줄의 꼴: `start <유닉스 초>`(실행을 시작함 — 하루 수) · `end <유닉스 초> <status>`(끝 — 결과별 수). 제출의 내용은 없다.
package usage

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type event struct {
	at      time.Time
	started bool   // true = start 줄 · false = end 줄
	status  string // end 줄의 결과
}

// Counter 는 오늘의 실행을 센다.
type Counter struct {
	directory  string
	dailyLimit int // 0 은 끔
	now        func() time.Time
	lockFile   *os.File // 상태 폴더의 잠금 — 프로세스가 끝날 때까지 쥔다(끝나면 커널이 푼다)

	mutex         sync.Mutex
	day           string
	events        []event
	yesterdayTail []event // 어제 파일에서 자정 전 한 시간의 것 — last_hour 가 자정을 넘어도 맞게(명세 §16)
}

// lockFileName 은 상태 폴더의 잠금 파일 — 같은 폴더를 쓰는 러너는 하나뿐이다(하루 수 · 바쁨의 전제 · 명세 §16).
const lockFileName = "runner.lock"

// writeAccess 는 access(2) 의 W_OK.
const writeAccess = 0x2

// Open 은 directory 를 만들고(없으면) 쓸 수 있는지 보고 잠근 뒤 오늘의 파일을 읽는다.
// 쓸 수 없거나 다른 프로세스가 잠가 두었으면 오류(러너는 뜨지 않는다).
func Open(directory string, dailyLimit int, now func() time.Time) (*Counter, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("상태 폴더를 만들지 못했다: %w", err)
	}
	if err := syscall.Access(directory, writeAccess); err != nil {
		return nil, fmt.Errorf("상태 폴더 %s 에 쓸 수 없다: %w", directory, err)
	}
	lockFile, err := os.OpenFile(filepath.Join(directory, lockFileName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("상태 폴더의 잠금 파일을 열지 못했다: %w", err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lockFile.Close()
		return nil, fmt.Errorf("상태 폴더 %s 를 다른 러너가 쓰고 있다(잠금 %s): %w", directory, lockFileName, err)
	}
	counter := &Counter{directory: directory, dailyLimit: dailyLimit, now: now, lockFile: lockFile}
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		lockFile.Close()
		return nil, err
	}
	return counter, nil
}

func dayOf(moment time.Time) string { return moment.Local().Format("2006-01-02") }

func (counter *Counter) filePath(day string) string {
	return filepath.Join(counter.directory, "usage-"+day+".log")
}

// loadToday 는 날이 바뀌었으면 오늘의 파일과 어제 파일의 끝부분(자정 전 한 시간)을 다시 읽는다(mutex 를 쥔 채로 부른다).
func (counter *Counter) loadToday() error {
	moment := counter.now()
	today := dayOf(moment)
	if counter.day == today {
		return nil
	}
	events, err := readEvents(counter.filePath(today))
	if err != nil {
		return err
	}
	year, month, day := moment.Local().Date()
	lastHourOfYesterday := time.Date(year, month, day, 0, 0, 0, 0, time.Local).Add(-time.Hour)
	yesterdayEvents, err := readEvents(counter.filePath(dayOf(lastHourOfYesterday)))
	if err != nil {
		return err
	}
	yesterdayTail := []event{}
	for _, recorded := range yesterdayEvents {
		if !recorded.at.Before(lastHourOfYesterday) {
			yesterdayTail = append(yesterdayTail, recorded)
		}
	}
	counter.day, counter.events, counter.yesterdayTail = today, events, yesterdayTail
	return nil
}

// readEvents 는 하루 파일 하나의 줄을 읽는다. 파일이 없으면 빈 목록.
func readEvents(path string) ([]event, error) {
	events := []event{}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return events, nil
	}
	if err != nil {
		return nil, fmt.Errorf("하루 수의 파일을 읽지 못했다: %w", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		seconds, parseErr := strconv.ParseInt(fields[1], 10, 64)
		if parseErr != nil {
			continue
		}
		switch {
		case fields[0] == "start":
			events = append(events, event{at: time.Unix(seconds, 0), started: true})
		case fields[0] == "end" && len(fields) == 3:
			events = append(events, event{at: time.Unix(seconds, 0), status: fields[2]})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("하루 수의 파일을 읽지 못했다: %w", err)
	}
	return events, nil
}

func (counter *Counter) append(line string) error {
	file, err := os.OpenFile(counter.filePath(counter.day), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.WriteString(line + "\n"); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// ErrLimitReached 는 오늘의 실행 수가 상한에 닿은 것.
var ErrLimitReached = fmt.Errorf("하루 실행 수의 상한에 닿았다")

// LimitReached 는 오늘의 실행 수가 상한에 닿았는가(0 이면 끔).
func (counter *Counter) LimitReached() (bool, error) {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		return false, err
	}
	return counter.dailyLimit > 0 && counter.startedCount(time.Time{}) >= counter.dailyLimit, nil
}

// Start 는 실행 하나를 시작으로 센다. 상한에 닿았으면 ErrLimitReached(세지 않는다), 기록하지 못하면 그 오류.
func (counter *Counter) Start() error {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		return err
	}
	if counter.dailyLimit > 0 && counter.startedCount(time.Time{}) >= counter.dailyLimit {
		return ErrLimitReached
	}
	moment := counter.now()
	if err := counter.append(fmt.Sprintf("start %d", moment.Unix())); err != nil {
		return fmt.Errorf("하루 수를 기록하지 못했다: %w", err)
	}
	counter.events = append(counter.events, event{at: moment, started: true})
	return nil
}

// Finish 는 실행 하나의 결과를 센다.
func (counter *Counter) Finish(status string) error {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		return err
	}
	moment := counter.now()
	if err := counter.append(fmt.Sprintf("end %d %s", moment.Unix(), status)); err != nil {
		return fmt.Errorf("실행의 결과를 기록하지 못했다: %w", err)
	}
	counter.events = append(counter.events, event{at: moment, status: status})
	return nil
}

func (counter *Counter) startedCount(since time.Time) int {
	count := 0
	for _, recorded := range counter.events {
		if recorded.started && !recorded.at.Before(since) {
			count++
		}
	}
	return count
}

// Window 는 /usage 의 한 구간.
type Window struct {
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
}

// Snapshot 은 오늘과 최근 한 시간.
type Snapshot struct {
	Today    Window `json:"today"`
	LastHour Window `json:"last_hour"`
}

// Snapshot 은 지금의 수를 돌려준다.
func (counter *Counter) Snapshot() (Snapshot, error) {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		return Snapshot{}, err
	}
	window := func(events []event, since time.Time) Window {
		total, byStatus := 0, map[string]int{}
		for _, recorded := range events {
			if recorded.at.Before(since) {
				continue
			}
			if recorded.started {
				total++
			} else {
				byStatus[recorded.status]++
			}
		}
		return Window{Total: total, ByStatus: byStatus}
	}
	// 최근 한 시간은 자정을 넘어도 맞다 — 어제 파일의 끝부분을 함께 본다(명세 §16).
	lastHourEvents := append(append([]event{}, counter.yesterdayTail...), counter.events...)
	return Snapshot{Today: window(counter.events, time.Time{}), LastHour: window(lastHourEvents, counter.now().Add(-time.Hour))}, nil
}
