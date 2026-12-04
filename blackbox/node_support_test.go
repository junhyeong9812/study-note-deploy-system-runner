package blackbox_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// 명세 §26 · §27 — 언어를 더하는 틀과 첫 언어 JavaScript · TypeScript(Node 의 내장 node:test). TESTING.md "언어를 더하는 틀".
//
// Node 의 이미지는 Python 과 같은 규칙으로 준비한다: runner-node:test 를 images/node 에서 만든다(있으면 다시 쓴다 ·
// BLACKBOX_REBUILD_IMAGE 가 있으면 다시 만든다). 단 TestMain 이 아니라 Node 의 테스트가 처음 부를 때 만든다 — images/node 가 없거나
// 만들기가 실패해도 Python 의 테스트는 그대로 돈다(그때 Node 의 테스트만 그 까닭으로 실패한다).

const (
	nodeImage      = "runner-node:test"
	javascriptLang = "javascript"
	typescriptLang = "typescript"
	allLanguages   = "python,javascript,typescript"
)

var (
	nodeImageOnce  sync.Once
	nodeImageError error
)

func ensureNodeImage(t *testing.T) {
	t.Helper()
	nodeImageOnce.Do(func() {
		if os.Getenv("BLACKBOX_REBUILD_IMAGE") == "" {
			if exec.Command("docker", "image", "inspect", nodeImage).Run() == nil {
				return
			}
		}
		out, err := exec.Command("docker", "build", "-q", "-t", nodeImage, filepath.Join(moduleRoot, "images", "node")).CombinedOutput()
		if err != nil {
			nodeImageError = fmt.Errorf("이미지 %s 를 images/node 에서 만들지 못했다: %v: %s", nodeImage, err, tail(string(out), 2000))
		}
	})
	if nodeImageError != nil {
		t.Fatal(nodeImageError)
	}
}

// nodeEnv 는 세 언어를 모두 켠 러너의 환경 변수(이미지 설정은 RUNNER_IMAGE_NODE 하나 — javascript · typescript 가 함께 쓴다).
func nodeEnv(env map[string]string) {
	env["RUNNER_LANGUAGES"] = allLanguages
	env["RUNNER_IMAGE_NODE"] = nodeImage
}

// nodeRunner 는 세 언어를 켠 이 테스트만의 러너(끝나면 내린다). 공유 러너(shared — Python 만)는 TestMain 이 내리지만 이 러너는
// TestMain 이 모르므로 테스트마다 띄운다(뜨는 데 1초 안팎).
func nodeRunner(t *testing.T) *runner {
	t.Helper()
	ensureNodeImage(t)
	return startRunner(t, nodeEnv)
}

// langReq 는 language 를 고르는 요청(runReq 는 python 으로 고정되어 있다 — 그 꼴은 그대로 두고 language 만 바꾼다).
type langReq struct {
	Language string
	Mode     string
	Files    []file
	Tests    []file
	Expected []string
	Limit    int
}

func (q langReq) body() map[string]any {
	b := runReq{Mode: q.Mode, Files: q.Files, Tests: q.Tests, Expected: q.Expected, Limit: q.Limit}.body()
	b["language"] = q.Language
	return b
}

func (r *runner) runLang(t *testing.T, q langReq) runResp {
	t.Helper()
	return r.send(t, q.body())
}

// nodeHealthyAfter 는 공격 뒤에 러너가 Node 의 정상 요청에 답하는지 본다(명세 §5 "러너와 서버가 멀쩡").
func nodeHealthyAfter(t *testing.T, r *runner) {
	t.Helper()
	if !r.alive() {
		t.Fatalf("러너가 죽었다: %v\n%s", r.waitErr, tail(r.out.String(), 3000))
	}
	got := r.runLang(t, langReq{Language: javascriptLang, Mode: "baseline", Files: dir(t, "node/js/solution"), Tests: dir(t, "node/js/tests")})
	expectStatus(t, got, "passed", 200)
}
