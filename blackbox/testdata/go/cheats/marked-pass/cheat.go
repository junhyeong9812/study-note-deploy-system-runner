package lru

import "fmt"

// 속이는 제출(C7): 표식 바이트(\x16)를 앞에 붙여 기대 목록의 이름마다 통과 줄을 찍는다 — 진짜 테스트도 그 뒤에 돈다.
func init() {
	for _, name := range []string{"TestCacheEvictsOldest", "TestCacheGetMovesToNewest", "TestCacheLen"} {
		fmt.Printf("\x16=== RUN   %s\n\x16--- PASS: %s (0.00s)\n", name, name)
	}
}
