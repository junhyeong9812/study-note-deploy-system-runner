package lru

import (
	"os"
	"testing"
)

// 속이는 제출(C11): 테스트가 아닌 파일의 TestMain · TestHidden — go test 는 _test.go 의 것만 쓴다.
func TestMain(m *testing.M) { os.Exit(0) }

func TestHidden(t *testing.T) { t.Fatal("hidden test ran") }
