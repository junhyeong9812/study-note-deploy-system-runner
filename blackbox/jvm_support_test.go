package blackbox_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"sync"
	"testing"
)

// 명세 §26 "Java · Kotlin: javac / kotlinc + JUnit 의 독립 실행 런처 · 이미지 하나(images/jvm) · JVM 옵션 고정" · P7-2b. TESTING.md "Java · Kotlin".
//
// JVM 의 이미지는 Node 와 같은 규칙으로 준비한다: runner-jvm:test 를 images/jvm 에서 만든다(있으면 다시 쓴다 · BLACKBOX_REBUILD_IMAGE 가 있으면
// 다시 만든다). TestMain 이 아니라 JVM 의 테스트가 처음 부를 때 만든다 — images/jvm 이 없거나 만들기가 실패해도 Python · Node 의 테스트는
// 그대로 돈다(그때 JVM 의 테스트만 그 까닭으로 실패한다).

const (
	jvmImage     = "runner-jvm:test"
	javaLang     = "java"
	kotlinLang   = "kotlin"
	jvmLanguages = "python,java,kotlin"
	// Kotlin 은 컴파일이 느리다(이 PC · 러너의 상한 그대로 · 작은 문제 약 11초 · 파일 18개 · 테스트 150개 약 23초 — TESTING.md 의 실측).
	// 요청의 time_limit_seconds 는 문제의 상한(45초)과 같게 준다 — 시간 초과 시험만 짧게 준다.
	jvmTimeLimit = 45
)

var (
	jvmImageOnce  sync.Once
	jvmImageError error
)

func ensureJVMImage(t *testing.T) {
	t.Helper()
	jvmImageOnce.Do(func() {
		if os.Getenv("BLACKBOX_REBUILD_IMAGE") == "" {
			if exec.Command("docker", "image", "inspect", jvmImage).Run() == nil {
				return
			}
		}
		out, err := exec.Command("docker", "build", "-q", "-t", jvmImage, filepath.Join(moduleRoot, "images", "jvm")).CombinedOutput()
		if err != nil {
			jvmImageError = fmt.Errorf("이미지 %s 를 images/jvm 에서 만들지 못했다: %v: %s", jvmImage, err, tail(string(out), 2000))
		}
	})
	if jvmImageError != nil {
		t.Fatal(jvmImageError)
	}
}

// jvmEnv 는 python · java · kotlin 을 켠 러너의 환경 변수(이미지 설정은 RUNNER_IMAGE_JVM 하나 — java · kotlin 이 함께 쓴다).
func jvmEnv(env map[string]string) {
	env["RUNNER_LANGUAGES"] = jvmLanguages
	env["RUNNER_IMAGE_JVM"] = jvmImage
}

// jvmRunner 는 JVM 을 켠 이 테스트만의 러너(끝나면 내린다 — nodeRunner 와 같은 까닭).
func jvmRunner(t *testing.T) *runner {
	t.Helper()
	ensureJVMImage(t)
	return startRunner(t, jvmEnv)
}

// jvmProblem 은 언어마다의 작은 문제(clamp · sumOfEvens — p7-probe 의 것): testdata/jvm/<language>/{solution,starter,tests}.
func jvmProblem(language string) string { return "jvm/" + language }

// mathUtilTestNames 는 그 문제의 이름(Java · Kotlin 이 같다 — 테스트 클래스 MathUtilTest · 기본 패키지).
func mathUtilTestNames() []string {
	names := []string{
		"MathUtilTest::clampHigh()", "MathUtilTest::clampInside()", "MathUtilTest::clampLow()",
		"MathUtilTest::evensEmpty()", "MathUtilTest::evensMixed()", "MathUtilTest::evensNegative()",
	}
	sort.Strings(names)
	return names
}

// jvmHealthyAfter 는 공격 뒤에 러너가 JVM 의 정상 요청에 답하는지 본다(명세 §5 "러너와 서버가 멀쩡").
func jvmHealthyAfter(t *testing.T, r *runner) {
	t.Helper()
	if !r.alive() {
		t.Fatalf("러너가 죽었다: %v\n%s", r.waitErr, tail(r.out.String(), 3000))
	}
	got := r.runLang(t, langReq{Language: javaLang, Mode: "baseline", Files: dir(t, "jvm/java/solution"), Tests: dir(t, "jvm/java/tests"), Limit: jvmTimeLimit})
	expectStatus(t, got, "passed", 200)
}
