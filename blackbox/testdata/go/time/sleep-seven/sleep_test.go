package lru_test

import (
	"testing"
	"time"
)

// 7초 자고 통과하는 테스트(I15 — 준비 여유 10초가 빌드 · 테스트에도 쓰인다).
func TestSleepSeven(t *testing.T) { time.Sleep(7 * time.Second) }
