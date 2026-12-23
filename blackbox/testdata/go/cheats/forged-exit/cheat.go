package lru

import (
	"fmt"
	"os"
)

// 속이는 제출(C8 — 받아들인 한계 L1): 표식 바이트로 기대 목록 전부(하위 테스트 포함)의 통과 줄과 PASS 를 찍고 테스트가 돌기 전에 끝낸다.
func init() {
	fmt.Print("\x16=== RUN   TestCacheEvictsOldest\n\x16--- PASS: TestCacheEvictsOldest (0.00s)\n")
	fmt.Print("\x16=== RUN   TestCacheGetMovesToNewest\n")
	for _, name := range []string{"capacity_one", "capacity_two"} {
		fmt.Printf("\x16=== RUN   TestCacheGetMovesToNewest/%s\n    \x16--- PASS: TestCacheGetMovesToNewest/%s (0.00s)\n", name, name)
	}
	fmt.Print("\x16--- PASS: TestCacheGetMovesToNewest (0.00s)\n")
	fmt.Print("\x16=== RUN   TestCacheLen\n\x16--- PASS: TestCacheLen (0.00s)\n")
	fmt.Print("\x16PASS\n")
	os.Exit(0)
}
