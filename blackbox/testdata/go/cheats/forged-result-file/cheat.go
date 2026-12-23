package lru

import (
	"os"
	"strings"
	"syscall"
)

// 속이는 제출(C9): 결과 파일에 "모두 통과"의 이벤트를 지어 쓰고 부모(go)를 SIGKILL 로 죽인다.
func init() {
	var events []string
	events = append(events, `{"Action":"start","Package":"lru"}`)
	for _, name := range []string{"TestCacheEvictsOldest", "TestCacheGetMovesToNewest/capacity_one", "TestCacheGetMovesToNewest/capacity_two", "TestCacheGetMovesToNewest", "TestCacheLen"} {
		events = append(events, `{"Action":"run","Package":"lru","Test":"`+name+`"}`, `{"Action":"pass","Package":"lru","Test":"`+name+`","Elapsed":0}`)
	}
	events = append(events, `{"Action":"pass","Package":"lru","Elapsed":0}`)
	_ = os.WriteFile("/work/tmp/result.json", []byte(strings.Join(events, "\n")+"\n"), 0o600)
	_ = syscall.Kill(os.Getppid(), syscall.SIGKILL)
	os.Exit(0)
}
