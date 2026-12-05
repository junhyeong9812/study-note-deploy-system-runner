package blackbox_test

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

// 계약 1(P7-2b): java · kotlin 을 RUNNER_LANGUAGES 로 켜고, 둘이 이미지 하나(RUNNER_IMAGE_JVM · 기본 runner-jvm:1)를 함께 쓴다 — Node 의
// RUNNER_IMAGE_NODE 와 같은 규칙(/health 의 images · 값의 검사 · /runs 는 요청한 언어의 이미지만 본다). 이 파일의 테스트는 JVM 의 이미지가
// 없어도 돈다(있지 않은 이미지 이름을 일부러 쓴다).

// 공유 러너(설정 없이 뜬 것 — Python 만)는 java · kotlin 을 받지 않는다(422 bad_language · 컨테이너를 띄우지 않는다).
func TestJVMLanguages_설정_없이_뜨면_java와_kotlin은_422_bad_language(t *testing.T) {
	r := shared(t)
	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			var got runResp
			expectNoContainer(t, func() {
				got = r.runLang(t, langReq{Language: language, Mode: "baseline", Files: dir(t, jvmProblem(language)+"/solution"), Tests: dir(t, jvmProblem(language)+"/tests")})
			})
			expectStatus(t, got, "invalid_input", 422)
			if got.Reason != "bad_language" {
				t.Fatalf("reason = %q, want bad_language\n%s", got.Reason, got)
			}
		})
	}
}

// java 만 켜면 kotlin 은 받지 않는다(같은 이미지를 쓰지만 켜는 것은 언어마다).
func TestJVMLanguages_켠_언어만_받는다(t *testing.T) {
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = "python,java"
		env["RUNNER_IMAGE_JVM"] = "runner-jvm:missing-" + randHex(4)
	})
	var got runResp
	expectNoContainer(t, func() {
		got = r.runLang(t, langReq{Language: kotlinLang, Mode: "baseline", Files: dir(t, "jvm/kotlin/solution"), Tests: dir(t, "jvm/kotlin/tests")})
	})
	expectStatus(t, got, "invalid_input", 422)
	if got.Reason != "bad_language" {
		t.Fatalf("reason = %q, want bad_language\n%s", got.Reason, got)
	}
}

// /health 는 켠 언어마다 이미지를 보이고(java · kotlin 은 RUNNER_IMAGE_JVM 하나를 본다) 하나라도 없으면 503 이다. /runs 는 요청한 언어의 이미지만 본다 —
// JVM 의 이미지가 없어도 Python 은 채점되고, java · kotlin 은 503 runner_error · image_missing 이며 컨테이너를 띄우지 않는다. 실행 줄에 language= 가 든다.
func TestJVMHealth_켠_언어마다_이미지를_보이고_JVM의_이미지가_없어도_Python은_채점된다(t *testing.T) {
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = " python , java , kotlin "
		env["RUNNER_IMAGE_JVM"] = "runner-jvm:missing-" + randHex(4)
	})
	code, m, _ := r.get(t, "/health", nil)
	if code != 503 || m["status"] != "degraded" || m["engine_reachable"] != true || m["image_present"] != false {
		t.Fatalf("/health = %d %v, want 503 · degraded · engine_reachable true · image_present false", code, m)
	}
	if want := map[string]any{"python": true, "java": false, "kotlin": false}; !reflect.DeepEqual(m["images"], want) {
		t.Fatalf("/health images = %v, want %v", m["images"], want)
	}

	py := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, py, "passed", 200)

	for _, language := range []string{javaLang, kotlinLang} {
		t.Run(language, func(t *testing.T) {
			id := "bb-jvm-missing-" + randHex(6)
			var got runResp
			expectNoContainer(t, func() {
				got = r.sendWith(t, langReq{Language: language, Mode: "baseline", Files: dir(t, jvmProblem(language)+"/solution"), Tests: dir(t, jvmProblem(language)+"/tests")}.body(), map[string]string{"X-Request-Id": id})
			})
			expectStatus(t, got, "runner_error", 503)
			if got.Reason != "image_missing" {
				t.Fatalf("reason = %q, want image_missing\n%s", got.Reason, got)
			}
			waitForRunLine(t, r, id, "language="+language)
		})
	}
}

// RUNNER_IMAGE_JVM 의 값에 공백이 들면(켠 언어의 것일 때만) 뜨지 않는다 — 까닭 한 줄에 그 설정의 이름. 켜지 않았으면 보지 않는다.
func TestJVMStartup_켠_JVM의_이미지_설정에_공백이_들면_뜨지_않는다(t *testing.T) {
	for _, languages := range []string{"python,java", "kotlin"} {
		t.Run(languages, func(t *testing.T) {
			env := baseEnv(t.TempDir())
			env["RUNNER_LANGUAGES"] = languages
			env["RUNNER_IMAGE_JVM"] = "runner-jvm:1 # 새 판"
			err, out := startExpectExit(t, env, 5*time.Second)
			if err == nil {
				t.Fatalf("종료 코드 0 으로 끝났다 — 실패로 끝나야 한다. 출력:\n%s", out)
			}
			if !strings.Contains(out, "RUNNER_IMAGE_JVM") {
				t.Fatalf("까닭(RUNNER_IMAGE_JVM 을 담은 줄)이 출력에 없다:\n%s", tail(out, 2000))
			}
		})
	}
	t.Run("대조: JVM 을 켜지 않으면 RUNNER_IMAGE_JVM 을 보지 않는다", func(t *testing.T) {
		startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = "python,javascript"
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
			env["RUNNER_IMAGE_JVM"] = "runner-jvm:1 # 새 판"
		})
	})
	t.Run("대조: 다섯 언어를 켜고 이미지가 없어도 뜬다(헬스가 알린다)", func(t *testing.T) {
		r := startRunner(t, func(env map[string]string) {
			env["RUNNER_LANGUAGES"] = "python,javascript,typescript,java,kotlin"
			env["RUNNER_IMAGE_NODE"] = "runner-node:missing-" + randHex(4)
			env["RUNNER_IMAGE_JVM"] = "runner-jvm:missing-" + randHex(4)
		})
		_, m, _ := r.get(t, "/health", nil)
		if want := map[string]any{"python": true, "javascript": false, "typescript": false, "java": false, "kotlin": false}; !reflect.DeepEqual(m["images"], want) {
			t.Fatalf("/health images = %v, want %v", m["images"], want)
		}
	})
}
