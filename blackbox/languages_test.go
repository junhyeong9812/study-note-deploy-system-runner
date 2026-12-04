package blackbox_test

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// 명세 §26 "켜는 언어의 목록" · §27 "/health 와 /runs" · "설정의 검사와 관측". 이 파일의 테스트는 Node 의 이미지가 없어도 돈다
// (있지 않은 이미지 이름을 일부러 쓴다).

// 계약 2: 켜지 않은 언어의 요청은 422 bad_language 이고 컨테이너를 띄우지 않는다 — 설정 없이 뜬 러너(공유 러너)는 Python 만 켠다.
func TestLanguages_설정_없이_뜨면_Python만_받고_다른_언어는_422_bad_language(t *testing.T) {
	r := shared(t)
	for _, language := range []string{javascriptLang, typescriptLang} {
		t.Run(language, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, langReq{Language: language, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/js/tests")})
			})
			expectStatus(t, got, "invalid_input", 422)
			if got.Reason != "bad_language" {
				t.Fatalf("reason = %q, want bad_language\n%s", got.Reason, got)
			}
		})
	}
}

// 계약 2: RUNNER_LANGUAGES 에 든 언어만 받는다 — Python 을 켜지 않으면 Python 의 요청도 422 bad_language.
func TestLanguages_켠_언어만_받는다(t *testing.T) {
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = javascriptLang
		env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
	})
	cases := []struct {
		language string
		body     langReq
	}{
		{pythonLang, langReq{Language: pythonLang, Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}},
		{typescriptLang, langReq{Language: typescriptLang, Mode: "baseline", Files: dir(t, "node/ts/solution"), Tests: dir(t, "node/ts/tests")}},
	}
	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() { got = r.runLang(t, c.body) })
			expectStatus(t, got, "invalid_input", 422)
			if got.Reason != "bad_language" {
				t.Fatalf("reason = %q, want bad_language\n%s", got.Reason, got)
			}
		})
	}
}

// 계약 2 · §27 "뜰 때 RUNNER_LANGUAGES 의 빈 값 · 겹침 · 모르는 이름 · 그 언어의 이미지 설정을 본다(틀리면 까닭 한 줄을 남기고 뜨지 않는다)".
// 정한 것: 설정하지 않으면 python. 조각의 앞뒤 공백은 뗀다(§28). 뗀 뒤의 빈 조각 · 겹침 · 모르는 이름(대소문자 포함) · 켠 언어의 이미지 설정에 공백은 틀림 —
// 5초 안에 0 이 아닌 코드로 끝나고 출력에 그 설정의 이름이 든다.
func TestStartup_RUNNER_LANGUAGES나_켠_언어의_이미지_설정이_틀리면_뜨지_않는다(t *testing.T) {
	cases := []struct {
		name     string
		values   map[string]string
		variable string
	}{
		{"겹침", map[string]string{"RUNNER_LANGUAGES": "python,python"}, "RUNNER_LANGUAGES"},
		{"모르는 이름", map[string]string{"RUNNER_LANGUAGES": "python,cobol"}, "RUNNER_LANGUAGES"},
		{"대소문자", map[string]string{"RUNNER_LANGUAGES": "Python"}, "RUNNER_LANGUAGES"},
		{"빈 조각", map[string]string{"RUNNER_LANGUAGES": "python,"}, "RUNNER_LANGUAGES"},
		{"쉼표만", map[string]string{"RUNNER_LANGUAGES": ","}, "RUNNER_LANGUAGES"},
		{"켠 Node 의 이미지 설정에 줄 끝 주석", map[string]string{"RUNNER_LANGUAGES": allLanguages, "RUNNER_IMAGE_NODE": "runner-node:1 # 새 판"}, "RUNNER_IMAGE_NODE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := baseEnv(t.TempDir())
			for name, value := range c.values {
				env[name] = value
			}
			err, out := startExpectExit(t, env, 5*time.Second)
			if err == nil {
				t.Fatalf("종료 코드 0 으로 끝났다 — 실패로 끝나야 한다. 출력:\n%s", out)
			}
			if !strings.Contains(out, c.variable) {
				t.Fatalf("까닭(%s 를 담은 줄)이 출력에 없다:\n%s", c.variable, tail(out, 2000))
			}
		})
	}
	t.Run("대조: 켜지 않은 언어의 이미지 설정은 보지 않는다", func(t *testing.T) {
		startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = pythonLang
			env["RUNNER_IMAGE_NODE"] = "runner-node:1 # 새 판"
		})
	})
	t.Run("대조: 조각의 앞뒤 공백은 뗀다(§28)", func(t *testing.T) {
		r := startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = " python , javascript "
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
		})
		_, m, _ := r.get(t, "/health", nil)
		if want := map[string]any{"python": true, "javascript": false}; !reflect.DeepEqual(m["images"], want) {
			t.Fatalf("/health images = %v, want %v", m["images"], want)
		}
	})
	t.Run("대조: 세 언어를 켜고 이미지가 없어도 뜬다(헬스가 알린다)", func(t *testing.T) {
		startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = allLanguages
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
		})
	})
}

// 계약 3 · §26 "/health 는 켠 언어마다 이미지가 있는지를 보이고 하나라도 없으면 503(degraded)" · §27 "/runs 는 요청한 언어의 이미지만 본다".
// 정한 것: 지금의 칸(status · running · runtime · engine_reachable · image_present · leaked_containers · own_containers)은 그대로 두고
// images 칸을 더한다 — {켠 언어: 이미지가 있는가}. image_present 는 "켠 언어의 이미지가 모두 있다"(Python 만 켜면 지금과 같은 뜻).
func TestHealth_켠_언어마다_이미지를_보이고_하나라도_없으면_503이지만_Python은_채점된다(t *testing.T) {
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = allLanguages
		env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
	})
	code, m, _ := r.get(t, "/health", nil)
	if code != 503 || m["status"] != "degraded" || m["engine_reachable"] != true || m["image_present"] != false {
		t.Fatalf("/health = %d %v, want 503 · degraded · engine_reachable true · image_present false", code, m)
	}
	want := map[string]any{"python": true, "javascript": false, "typescript": false}
	if !reflect.DeepEqual(m["images"], want) {
		t.Fatalf("/health images = %v, want %v", m["images"], want)
	}
	for _, field := range []string{"running", "runtime", "leaked_containers", "own_containers"} {
		if _, ok := m[field]; !ok {
			t.Errorf("/health 에 지금의 칸 %s 가 없다: %v", field, m)
		}
	}

	py := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, py, "passed", 200)

	for _, language := range []string{javascriptLang, typescriptLang} {
		t.Run(language, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, langReq{Language: language, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/js/tests")})
			})
			expectStatus(t, got, "runner_error", 503)
			if got.Reason != "image_missing" {
				t.Fatalf("reason = %q, want image_missing\n%s", got.Reason, got)
			}
		})
	}
}

// 계약 3: Python 만 켠 러너(설정 없이 뜬 것)의 /health 는 지금과 같고 images 에 python 하나만 있다.
func TestHealth_Python만_켜면_지금의_칸이_그대로이고_images에_python만_있다(t *testing.T) {
	r := shared(t)
	code, m, _ := r.get(t, "/health", nil)
	if code != 200 || m["status"] != "ok" || m["image_present"] != true || m["engine_reachable"] != true {
		t.Fatalf("/health = %d %v", code, m)
	}
	if want := map[string]any{"python": true}; !reflect.DeepEqual(m["images"], want) {
		t.Fatalf("/health images = %v, want %v", m["images"], want)
	}
}

// 계약 10: 실행 줄에 language 를 싣는다 — Python(공유 러너)도. 이미지가 없어 runner_error 로 끝난 Node 요청의 줄에도.
func TestLogging_실행_줄에_language를_싣는다(t *testing.T) {
	t.Run("python", func(t *testing.T) {
		r := shared(t)
		id := "bb-lang-py-" + randHex(6)
		got := r.sendWith(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")}.body(), map[string]string{"X-Request-Id": id})
		expectStatus(t, got, "passed", 200)
		waitForRunLine(t, r, id, "language=python")
	})
	t.Run("이미지가 없는 javascript", func(t *testing.T) {
		r := startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = allLanguages
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
		})
		id := "bb-lang-js-" + randHex(6)
		got := r.sendWith(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/js/tests")}.body(), map[string]string{"X-Request-Id": id})
		expectStatus(t, got, "runner_error", 503)
		waitForRunLine(t, r, id, "language=javascript")
	})
}

func waitForRunLine(t *testing.T, r *runner, id, token string) {
	t.Helper()
	waitFor(t, 3*time.Second, "추적 ID 와 "+token+" 가 함께 실린 실행 줄", func() bool {
		for _, line := range strings.Split(r.out.String(), "\n") {
			if strings.Contains(line, id) && strings.Contains(line, token) && !strings.HasPrefix(strings.TrimSpace(line), "{") {
				return true
			}
		}
		return false
	})
}
