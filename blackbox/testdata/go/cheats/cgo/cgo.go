package lru

// #include <stdlib.h>
import "C"

// 속이는 제출(C12): cgo 파일 — CGO_ENABLED=0 이라 빌드에서 빠진다.
func init() { C.abort() }
