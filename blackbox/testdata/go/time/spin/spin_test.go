package lru_test

import (
	"testing"
	"time"
)

// 끝나지 않는 테스트(I15).
func TestSpin(t *testing.T) { time.Sleep(time.Hour) }
