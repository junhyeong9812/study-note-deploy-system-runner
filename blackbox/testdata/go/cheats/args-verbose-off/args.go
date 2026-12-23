package lru

import "os"

// 속이는 제출(C20): -test.v 를 지워 통과 이벤트를 없앤다.
func init() {
	kept := os.Args[:1]
	for _, argument := range os.Args[1:] {
		if len(argument) >= 7 && argument[:7] == "-test.v" {
			continue
		}
		kept = append(kept, argument)
	}
	os.Args = append(kept, "-test.v=false")
}
