package lru_test

import (
	"fmt"
	"strings"
	"testing"
)

// 테스트가 2MiB 를 찍는다 — 결과 파일이 1MiB 를 넘어 정직한 풀이도 no_result 이고, 고정 명령이 알림 줄을 찍는다(받아들인 한계 L7 · Q3).
func TestFlood(t *testing.T) {
	line := strings.Repeat("x", 1023)
	for index := 0; index < 2048; index++ {
		fmt.Println(line)
	}
}
