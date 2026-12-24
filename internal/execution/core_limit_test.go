package execution

import (
	"reflect"
	"testing"

	"runner/internal/language"
)

// 비정상 종료가 호스트의 코어 덤프 처리기(core_pattern 의 파이프 — 호스트의 root 로 돈다)를 부르지 않게 코어 한도는 모든 언어에서 1 이다.
// 깨지면 빨강: Ulimits 를 빼거나 0 으로 두면(커널은 파이프일 때 0 을 보지 않는다).
func TestRun_코어_한도는_모든_언어에서_1이다(t *testing.T) {
	want := []any{map[string]any{"Name": "core", "Soft": 1.0, "Hard": 1.0}}
	for _, languageName := range language.Names() {
		t.Run(languageName, func(t *testing.T) {
			_, containerBody := runOnRecordingEngine(t, languageName)
			hostConfiguration, _ := containerBody["HostConfig"].(map[string]any)
			if !reflect.DeepEqual(hostConfiguration["Ulimits"], want) {
				t.Errorf("HostConfig.Ulimits = %v, want %v", hostConfiguration["Ulimits"], want)
			}
		})
	}
}
