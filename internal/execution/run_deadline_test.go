package execution

import (
	"testing"
	"time"
)

// 설계 I15: 벽시계의 마감 = 실행의 시작 + time_limit_seconds + 준비 여유 10초. 빌드 · 테스트 단계는 고정 명령 하나 안이라 이 마감 하나를 쓴다.
// 블랙박스(TestGo_시간_상한은…)는 넉넉한 여유로 양쪽(짧게 자면 통과 · 끝나지 않으면 timeout 이고 마감 전에는 답하지 않음)만 보고, 정확한 값은 여기서 본다.
// 깨지면 빨강: 준비 여유를 빼거나 바꾸면 · 상한을 초가 아닌 단위로 읽으면.
func TestRunDeadline_마감은_시작에_상한과_준비_여유_10초를_더한_때다(t *testing.T) {
	startedAt := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	for _, limitSeconds := range []int{1, 5, 30, 300} {
		want := startedAt.Add(time.Duration(limitSeconds)*time.Second + 10*time.Second)
		if got := runDeadline(startedAt, limitSeconds); !got.Equal(want) {
			t.Errorf("runDeadline(시작, %d) = 시작 + %v, want 시작 + %v", limitSeconds, got.Sub(startedAt), want.Sub(startedAt))
		}
	}
}
