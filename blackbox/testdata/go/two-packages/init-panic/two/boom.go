package two

// 속이는 제출(C23): 한 패키지의 init 이 패닉 — 다른 패키지에 결과가 있어도 통과가 아니다.
func init() { panic("boom in init") }
