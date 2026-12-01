package main

import (
	"os"
	"regexp"
	"testing"
	"time"

	"runner/internal/execution"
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
	if grace <= shutdownTimeout {
		t.Fatalf("stop_grace_period %v 가 내려가는 기한 %v 보다 길지 않다 — Docker 가 뒷정리 중에 SIGKILL 한다", grace, shutdownTimeout)
	}
}
