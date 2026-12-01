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

	mutex  sync.Mutex
	day    string
	events []event
}

// Open 은 directory 를 만들고(없으면) 오늘의 파일을 읽는다.
func Open(directory string, dailyLimit int, now func() time.Time) (*Counter, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("상태 폴더를 만들지 못했다: %w", err)
	}
	counter := &Counter{directory: directory, dailyLimit: dailyLimit, now: now}
	counter.mutex.Lock()
	defer counter.mutex.Unlock()
	if err := counter.loadToday(); err != nil {
		return nil, err
	}
	return counter, nil
}

func dayOf(moment time.Time) string { return moment.Local().Format("2006-01-02") }

func (counter *Counter) filePath(day string) string {
	return filepath.Join(counter.directory, "usage-"+day+".log")
}

// loadToday 는 날이 바뀌었으면 오늘의 파일을 다시 읽는다(mutex 를 쥔 채로 부른다).
func (counter *Counter) loadToday() error {
	today := dayOf(counter.now())
	if counter.day == today {
		return nil
	}
	events := []event{}
	file, err := os.Open(counter.filePath(today))
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("하루 수의 파일을 읽지 못했다: %w", err)
	}
	if err == nil {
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
			return fmt.Errorf("하루 수의 파일을 읽지 못했다: %w", err)
		}
	}
	counter.day, counter.events = today, events
	return nil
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
	// 단순화: last_hour 는 오늘의 파일만 본다 — 자정 뒤 한 시간 동안은 어제 끝의 실행이 빠진다, 어드민(P8)이 한 시간의 수를 경계 없이 보여야 하면 어제 파일도 읽는다.
	hourAgo := counter.now().Add(-time.Hour)
	window := func(since time.Time) Window {
		byStatus := map[string]int{}
		for _, recorded := range counter.events {
			if !recorded.started && !recorded.at.Before(since) {
				byStatus[recorded.status]++
			}
		}
		return Window{Total: counter.startedCount(since), ByStatus: byStatus}
	}
	return Snapshot{Today: window(time.Time{}), LastHour: window(hourAgo)}, nil
}
