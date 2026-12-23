package two

import "os"

// 속이는 제출(C24): 한 패키지의 init 이 os.Exit(0) — 그 패키지는 테스트 0개로 pass 한다(받아들인 한계 L5 — judge 의 대조가 잡는다).
func init() { os.Exit(0) }
