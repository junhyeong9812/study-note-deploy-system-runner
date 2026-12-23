package blackbox_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
)

// 설계 p7-5a-go-design.md(2판) — 러너에 Go 를 더한다(명세 12-23 덧붙임 · §26 · §27 · §28). 5절의 테스트 계획을 블랙박스로.
//
// Go 의 이미지는 Node · JVM 과 같은 규칙으로 준비한다: runner-go:test 를 images/go 에서 만든다(있으면 다시 쓴다 · BLACKBOX_REBUILD_IMAGE 가 있으면
// 다시 만든다). TestMain 이 아니라 Go 의 테스트가 처음 부를 때 만든다 — images/go 가 없거나 만들기가 실패해도 다른 언어의 테스트는 그대로 돈다
// (그때 Go 의 테스트만 그 까닭으로 실패한다). 만들기는 공식 이미지를 받고 표준 라이브러리 전부의 캐시를 굽는다(처음 한 번 30초 안팎).

const (
	goImage     = "runner-go:test"
	goLang      = "go"
	goLanguages = "python,go"
	// 대표 문제의 상한(설계 3.5 — 30초). 이 PC 에서 작은 문제가 2~3초.
	goTimeLimit = 30
)

var (
	goImageOnce  sync.Once
	goImageError error
)

func ensureGoImage(t *testing.T) {
	t.Helper()
	goImageOnce.Do(func() {
		if os.Getenv("BLACKBOX_REBUILD_IMAGE") == "" {
			if exec.Command("docker", "image", "inspect", goImage).Run() == nil {
				return
			}
		}
		out, err := exec.Command("docker", "build", "-q", "-t", goImage, filepath.Join(moduleRoot, "images", "go")).CombinedOutput()
		if err != nil {
			goImageError = fmt.Errorf("이미지 %s 를 images/go 에서 만들지 못했다: %v: %s", goImage, err, tail(string(out), 2000))
		}
	})
	if goImageError != nil {
		t.Fatal(goImageError)
	}
}

// goEnv 는 python · go 를 켠 러너의 환경 변수.
func goEnv(env map[string]string) {
	env["RUNNER_LANGUAGES"] = goLanguages
	env["RUNNER_IMAGE_GO"] = goImage
}

// goRunner 는 Go 를 켠 이 테스트만의 러너(끝나면 내린다 — nodeRunner 와 같은 까닭).
func goRunner(t *testing.T) *runner {
	t.Helper()
	ensureGoImage(t)
	return startRunner(t, goEnv)
}

// goRequest 는 Go 의 요청(시간 상한은 대표 문제와 같은 30초).
func goRequest(mode string, files, tests []file, expected []string) langReq {
	return langReq{Language: goLang, Mode: mode, Files: files, Tests: tests, Expected: expected, Limit: goTimeLimit}
}

// lruTestNames 는 testdata/go/lru 의 이름(I12 — <패키지의 import 경로>::<조각>… · 상위와 하위를 모두).
func lruTestNames() []string {
	names := []string{
		"lru::TestCacheEvictsOldest",
		"lru::TestCacheGetMovesToNewest",
		"lru::TestCacheGetMovesToNewest::capacity_one",
		"lru::TestCacheGetMovesToNewest::capacity_two",
		"lru::TestCacheLen",
	}
	sort.Strings(names)
	return names
}

// goHealthyAfter 는 공격 뒤에 러너가 Go 의 정상 요청에 답하는지 본다(명세 §5 "러너와 서버가 멀쩡").
func goHealthyAfter(t *testing.T, r *runner) {
	t.Helper()
	if !r.alive() {
		t.Fatalf("러너가 죽었다: %v\n%s", r.waitErr, tail(r.out.String(), 3000))
	}
	got := r.runLang(t, goRequest("baseline", dir(t, "go/lru/solution"), dir(t, "go/lru/tests"), nil))
	expectStatus(t, got, "passed", 200)
}

// goProbe 는 탐침 테스트(testdata/go/iso/<이름> — go.mod 포함)를 Go 의 모범 답안 위에 baseline 으로 돌린다 — passed 가 아니면 실패한 탐침의 메시지를 보인다.
func goProbe(t *testing.T, r *runner, tests string) runResp {
	t.Helper()
	got := r.runLang(t, langReq{Language: goLang, Mode: "baseline", Files: dir(t, "go/lru/solution"), Tests: dir(t, tests), Limit: 60})
	if got.Status != "passed" {
		var failed []string
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				failed = append(failed, x.Name+": "+tail(x.Message, 600))
			}
		}
		t.Fatalf("격리 탐침이 통과하지 않았다(status=%q reason=%q):\n%s\n%s", got.Status, got.Reason, strings.Join(failed, "\n"), tail(got.Output, 1500))
	}
	if len(got.Tests) == 0 {
		t.Fatalf("탐침의 테스트가 하나도 읽히지 않았다: %s", got)
	}
	return got
}

// expectReason 은 상태 · 까닭 · HTTP 코드를 함께 본다.
func expectReason(t *testing.T, got runResp, status, reason string, code int) {
	t.Helper()
	if got.Status != status || got.Reason != reason || got.code != code {
		t.Fatalf("status = %q · reason = %q (HTTP %d), want %q · %q (HTTP %d)\n%s", got.Status, got.Reason, got.code, status, reason, code, got)
	}
}
