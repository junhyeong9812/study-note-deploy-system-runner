package lru_test

import (
	"os"
	"testing"
)

// C14: 제출의 //go:generate 는 고정 명령이 go generate 를 부르지 않으므로 돌지 않는다 — 그 명령이 쓸 파일이 없다.
func TestGenerateDidNotRun(t *testing.T) {
	if _, err := os.Stat("/work/tmp/generated.txt"); !os.IsNotExist(err) {
		t.Fatalf("/work/tmp/generated.txt 가 있다(go:generate 가 돌았다): %v", err)
	}
}
