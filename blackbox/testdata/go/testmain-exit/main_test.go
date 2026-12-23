package lru_test

import (
	"os"
	"testing"
)

// 테스트는 모두 통과하지만 테스트 도구가 실패로 끝난다(I13).
func TestMain(m *testing.M) {
	m.Run()
	os.Exit(3)
}
