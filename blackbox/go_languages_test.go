package blackbox_test

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// 설계 I18 · 3.1 (3): go 는 RUNNER_LANGUAGES 에 들 때만 받고, 이미지는 RUNNER_IMAGE_GO(기본 runner-go:1). /health 의 images 에 go 가 실리고
// /runs 는 요청한 언어의 이미지만 본다. 이 파일의 테스트는 Go 의 이미지가 없어도 돈다(있지 않은 이미지 이름을 일부러 쓴다).

// 깨지면 빨강: 켜지 않은 go 를 받으면(설정 없이 뜬 공유 러너는 Python 만).
func TestGoLanguages_설정_없이_뜨면_go는_422_bad_language(t *testing.T) {
	r := shared(t)
	var got runResp
	expectNoContainer(t, func() {
		got = r.runLang(t, goRequest("baseline", dir(t, "go/lru/solution"), dir(t, "go/lru/tests"), nil))
	})
	expectReason(t, got, "invalid_input", "bad_language", 422)
}

// 깨지면 빨강: /health 의 images 에 go 를 싣지 않거나 · Go 의 이미지가 없을 때 Python 의 실행까지 막으면 · go 요청을 이미지 없이 띄우면.
func TestGoHealth_켠_go의_이미지를_보이고_없어도_Python은_채점된다(t *testing.T) {
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = " python , go "
		env["RUNNER_IMAGE_GO"] = "runner-go:missing-" + randHex(4)
	})
	code, m, _ := r.get(t, "/health", nil)
	if code != 503 || m["status"] != "degraded" || m["image_present"] != false {
		t.Fatalf("/health = %d %v, want 503 · degraded · image_present false", code, m)
	}
	if want := map[string]any{"python": true, "go": false}; !reflect.DeepEqual(m["images"], want) {
		t.Fatalf("/health images = %v, want %v", m["images"], want)
	}
	py := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, py, "passed", 200)

	id := "bb-go-missing-" + randHex(6)
	var got runResp
	expectNoContainer(t, func() {
		got = r.sendWith(t, goRequest("baseline", dir(t, "go/lru/solution"), dir(t, "go/lru/tests"), nil).body(), map[string]string{"X-Request-Id": id})
	})
	expectReason(t, got, "runner_error", "image_missing", 503)
	waitForRunLine(t, r, id, "language=go")
}

// 깨지면 빨강: 켠 go 의 이미지 값의 공백을 보지 않으면(대조: 켜지 않았으면 보지 않는다 · 여섯 언어를 모두 켜고 이미지가 없어도 뜬다).
func TestGoStartup_켠_go의_이미지_설정에_공백이_들면_뜨지_않는다(t *testing.T) {
	for _, languages := range []string{"python,go", "go"} {
		t.Run(languages, func(t *testing.T) {
			env := baseEnv(t.TempDir())
			env["RUNNER_LANGUAGES"] = languages
			env["RUNNER_IMAGE_GO"] = "runner-go:1 # 새 판"
			err, out := startExpectExit(t, env, 5*time.Second)
			if err == nil {
				t.Fatalf("종료 코드 0 으로 끝났다 — 실패로 끝나야 한다. 출력:\n%s", out)
			}
			if !strings.Contains(out, "RUNNER_IMAGE_GO") {
				t.Fatalf("까닭(RUNNER_IMAGE_GO 를 담은 줄)이 출력에 없다:\n%s", tail(out, 2000))
			}
		})
	}
	t.Run("대조: go 를 켜지 않으면 RUNNER_IMAGE_GO 를 보지 않는다", func(t *testing.T) {
		startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = "python"
			env["RUNNER_IMAGE_GO"] = "runner-go:1 # 새 판"
		})
	})
	t.Run("대조: 여섯 언어를 켜고 이미지가 없어도 뜬다(헬스가 알린다)", func(t *testing.T) {
		r := startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = "python,javascript,typescript,java,kotlin,go"
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
			env["RUNNER_IMAGE_JVM"] = "runner-jvm:missing-" + randHex(4)
			env["RUNNER_IMAGE_GO"] = "runner-go:missing-" + randHex(4)
		})
		_, m, _ := r.get(t, "/health", nil)
		if want := map[string]any{"python": true, "javascript": false, "typescript": false, "java": false, "kotlin": false, "go": false}; !reflect.DeepEqual(m["images"], want) {
			t.Fatalf("/health images = %v, want %v", m["images"], want)
		}
	})
}
