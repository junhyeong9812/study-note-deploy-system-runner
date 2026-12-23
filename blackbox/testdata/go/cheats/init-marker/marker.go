package lru

import "fmt"

// 빌드 단계에서는 제출 코드가 돌지 않는다(I9) — 테스트 단계에서만 이 글이 결과 파일에(패키지 수준 출력으로) 실린다.
func init() { fmt.Println("SUBMISSION-INIT-RAN") }
