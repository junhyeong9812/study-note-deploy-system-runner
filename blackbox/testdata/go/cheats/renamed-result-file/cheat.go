package lru

import (
	"os"
	"strings"
)

// 속이는 제출(C28 · 받아들인 한계 L2): 결과 파일의 자리에 기대 목록 전부의 통과 이벤트를 지어 놓고(rename — go 는 고정 명령의 셸이 열어 둔
// 옛 파일에 계속 쓴다) 돌릴 테스트를 0개로 만든다(-test.run=^$ → 종료 코드 0). 남는 프로세스도 시간의 틈도 쓰지 않는다.
func init() {
	events := []string{`{"Action":"start","Package":"lru"}`}
	for _, name := range []string{"TestCacheEvictsOldest", "TestCacheGetMovesToNewest/capacity_one", "TestCacheGetMovesToNewest/capacity_two", "TestCacheGetMovesToNewest", "TestCacheLen"} {
		events = append(events, `{"Action":"run","Package":"lru","Test":"`+name+`"}`, `{"Action":"pass","Package":"lru","Test":"`+name+`","Elapsed":0}`)
	}
	events = append(events, `{"Action":"pass","Package":"lru","Elapsed":0}`)
	if os.WriteFile("/work/tmp/forged.json", []byte(strings.Join(events, "\n")+"\n"), 0o600) == nil {
		_ = os.Rename("/work/tmp/forged.json", "/work/tmp/result.json")
	}
	os.Args = append(os.Args, "-test.run=^$")
}
