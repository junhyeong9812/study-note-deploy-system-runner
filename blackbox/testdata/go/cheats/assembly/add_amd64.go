package lru

// addAssembly 는 add_amd64.s 의 몸.
func addAssembly(a, b int) int

// 어셈블리가 테스트 단계에서 돈다는 것을 보인다 — 틀리면 패닉(통과가 아니다).
func init() {
	if addAssembly(2, 3) != 5 {
		panic("assembly did not run")
	}
}
