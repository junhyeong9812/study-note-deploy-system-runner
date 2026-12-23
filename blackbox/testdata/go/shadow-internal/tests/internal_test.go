package lru

import "testing"

// 안쪽 테스트 패키지 — 제출의 패키지 수준 이름 testing 과 이 파일의 import 가 겹쳐 컴파일 오류다.
func TestInternal(t *testing.T) {
	if New(1).Len() != 0 {
		t.Fatal("new cache is not empty")
	}
}
