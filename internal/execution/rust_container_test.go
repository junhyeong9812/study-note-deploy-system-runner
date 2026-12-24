package execution

import (
	"reflect"
	"sort"
	"testing"

	"runner/internal/language"
)

// 설계 p7-5c-rust-design.md S2 "나머지 격리는 Rust 에서도 같다": 엔진이 받는 컨테이너 만들기의 몸이 언어마다 달라도 되는 것은 이미지 · 환경 변수 ·
// 작업 볼륨의 이름과 옵션뿐이다(볼륨의 옵션은 volume_options_test.go 가 본다).
// 깨지면 빨강: Rust 에만 권한 · 상한 · 네트워크 · 읽기 전용 루트 가운데 하나를 다르게 주면 · 다른 언어에 Rust 의 환경 변수를 넘기면.
func TestRun_Rust의_컨테이너는_이미지와_환경_변수_말고는_다른_언어와_같다(t *testing.T) {
	common := func(languageName string) (body map[string]any) {
		t.Helper()
		_, body = runOnRecordingEngine(t, languageName)
		if body["Image"] != "runner-"+languageName+":fake" {
			t.Errorf("%s: Image = %v", languageName, body["Image"])
		}
		settings, _ := language.Lookup(languageName)
		var environment []string
		entries, _ := body["Env"].([]any)
		for _, entry := range entries {
			text, _ := entry.(string)
			environment = append(environment, text)
		}
		want := append([]string(nil), settings.Environment...)
		sort.Strings(environment)
		sort.Strings(want)
		if !reflect.DeepEqual(environment, want) {
			t.Errorf("%s: Env = %q, want 언어 설정의 %q", languageName, environment, want)
		}
		delete(body, "Image")
		delete(body, "Env")
		delete(body, "Labels") // 만든 시각이 든다
		mounts := body["HostConfig"].(map[string]any)["Mounts"].([]any)
		if len(mounts) != 1 {
			t.Fatalf("%s: Mounts = %v, want 하나", languageName, mounts)
		}
		mount := mounts[0].(map[string]any)
		delete(mount, "Source")
		delete(mount, "VolumeOptions")
		return body
	}
	rust := common("rust")
	host := rust["HostConfig"].(map[string]any)
	if host["NetworkMode"] != "none" || host["ReadonlyRootfs"] != true || !reflect.DeepEqual(host["CapDrop"], []any{"ALL"}) {
		t.Fatalf("Rust 의 HostConfig = %v, want 네트워크 none · 읽기 전용 루트 · CapDrop ALL", host)
	}
	for _, languageName := range []string{"python", "javascript", "typescript", "java", "kotlin", "go"} {
		if other := common(languageName); !reflect.DeepEqual(other, rust) {
			t.Errorf("%s 의 컨테이너가 Rust 와 다르다:\n%v\n%v", languageName, other, rust)
		}
	}
}
