package blackbox_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// 설계 p7-5c-rust-design.md — 러너에 Rust 를 더한다(명세 §26 · §27 · §28). TESTING.md "Rust".
//
// Rust 의 이미지는 다른 언어와 같은 규칙으로 준비한다: runner-rust:test 를 images/rust 에서 만든다(있으면 다시 쓴다 · BLACKBOX_REBUILD_IMAGE 가 있으면
// 다시 만든다). TestMain 이 아니라 Rust 의 테스트가 처음 부를 때 만든다 — 만들기가 실패하면 Rust 의 테스트만 그 까닭으로 실패한다.

const (
	rustImage     = "runner-rust:test"
	rustLang      = "rust"
	rustLanguages = "python,rust"
	// 대표 문제의 상한(설계 3.1 — 30초). 이 PC 에서 작은 문제가 2~4초.
	rustTimeLimit = 30
)

var (
	rustImageOnce  sync.Once
	rustImageError error
)

func ensureRustImage(t *testing.T) {
	t.Helper()
	rustImageOnce.Do(func() {
		if os.Getenv("BLACKBOX_REBUILD_IMAGE") == "" {
			if exec.Command("docker", "image", "inspect", rustImage).Run() == nil {
				return
			}
		}
		out, err := exec.Command("docker", "build", "-q", "-t", rustImage, filepath.Join(moduleRoot, "images", "rust")).CombinedOutput()
		if err != nil {
			rustImageError = fmt.Errorf("이미지 %s 를 images/rust 에서 만들지 못했다: %v: %s", rustImage, err, tail(string(out), 2000))
		}
	})
	if rustImageError != nil {
		t.Fatal(rustImageError)
	}
}

// rustRunner 는 Rust 를 켠 이 테스트만의 러너(끝나면 내린다 — nodeRunner 와 같은 까닭).
func rustRunner(t *testing.T) *runner {
	t.Helper()
	ensureRustImage(t)
	return startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = rustLanguages
		env["RUNNER_IMAGE_RUST"] = rustImage
	})
}

func rustRequest(mode string, files, tests []file, expected []string) langReq {
	return langReq{Language: rustLang, Mode: mode, Files: files, Tests: tests, Expected: expected, Limit: rustTimeLimit}
}

// rustCheat 는 풀이 base(solution · wrong)에 속이는 제출 name 의 파일을 겹친 것.
func rustCheat(t *testing.T, base, name string) []file {
	t.Helper()
	return merge(dir(t, "rust/lru/"+base), dir(t, "rust/cheats/"+name)...)
}

// rustTestNames 는 testdata/rust/lru 의 이름(<테스트 파일>::<모듈>::<함수>) — 정렬.
func rustTestNames() []string {
	return []string{
		"cache::evicts_oldest", "cache::put_then_get", "cache::zero_capacity_panics", "cache::순서::다시_넣으면_최근",
		"speed::many_operations",
	}
}
