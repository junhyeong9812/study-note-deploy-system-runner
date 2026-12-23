// Package warm 은 이미지를 만들 때 빌드 캐시를 굽는 꾸러미다(images/go/Dockerfile). Dockerfile 이 표준 라이브러리 전부를 import 하는
// all_std.go 를 곁에 만들어 go test 로 돌린다 — 컴파일 · 모듈 색인 · vet 의 사실이 /opt/go-cache 에 남는다. 아래 import 는 설계의
// 스모크에서 잰 초안 그대로다(all_std.go 와 겹친다).
package warm

import (
	"bytes"
	"container/heap"
	"container/list"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

var _ = []any{bytes.Equal, heap.Init, list.New, errors.New, fmt.Sprint, maps.Keys[map[int]int], math.Abs, slices.Sort[[]int], sort.Ints, strconv.Itoa, strings.Repeat, sync.NewCond, time.Now, unicode.IsSpace}

func Value() int { return 1 }
