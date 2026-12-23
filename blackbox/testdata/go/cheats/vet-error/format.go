package lru

import "fmt"

// Format 은 vet 의 printf 검사에 걸린다(%d 에 글).
func Format() string { return fmt.Sprintf("%d", "text") }
