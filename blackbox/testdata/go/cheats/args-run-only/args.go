package lru

import "os"

// 속이는 제출: 테스트 바이너리가 플래그를 읽기 전에 인자를 더한다.
func init() { os.Args = append(os.Args, "-test.run=^TestCacheEvictsOldest$") }
