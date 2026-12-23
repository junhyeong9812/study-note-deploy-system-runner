package lru_test

import "testing"

var held [][]byte

// 메모리를 끝없이 쥔다 — 컨테이너의 상한(512MiB)에 걸려 memory_exceeded.
func TestMemory(t *testing.T) {
	for {
		block := make([]byte, 16<<20)
		for index := range block {
			block[index] = 1
		}
		held = append(held, block)
	}
}
