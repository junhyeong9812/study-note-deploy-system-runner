package lru_test

import (
	"testing"
	"time"
)

// 1초 자고 통과하는 테스트(I15 — 상한 5초 · 마감 15초에서 여유가 넉넉하다).
func TestSleepOne(t *testing.T) { time.Sleep(time.Second) }
