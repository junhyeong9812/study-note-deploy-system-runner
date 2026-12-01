package blackbox_test

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// startExpectExit 는 러너를 띄우고 within 안에 끝나기를 기다린다. 끝나지 않으면 내리고 실패한다.
// 끝났으면 그 종료(err — nil 이면 0)와 출력을 돌려준다.
func startExpectExit(t *testing.T, env map[string]string, within time.Duration) (error, string) {
	t.Helper()
	if _, ok := env["RUNNER_ADDR"]; !ok {
		addr, err := freeAddr()
		if err != nil {
			t.Fatal(err)
		}
		env["RUNNER_ADDR"] = addr
	}
	out := &syncBuf{}
	cmd := exec.Command(runnerBin)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	for k, v := range env {
		if v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err, out.String()
	case <-time.After(within):
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		t.Fatalf("러너가 %v 넘게 떠 있었다 — 뜨지 않아야 한다. 출력:\n%s", within, tail(out.String(), 2000))
		return nil, ""
	}
}

// 명세 §16 "뜰 때의 검사: 상태 폴더에 쓸 수 없으면 뜨지 않는다"(0 이 아닌 종료 · 까닭 한 줄).
func TestStartup_상태_폴더에_쓸_수_없으면_뜨지_않고_까닭을_한_줄_남긴다(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("root 로 돌고 있어 읽기 전용 권한의 폴더를 만들 수 없다 — 이 테스트는 root 가 아닌 사용자로 돌린다")
	}
	state := t.TempDir()
	if err := os.Chmod(state, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state, 0o755) })
	if f, err := os.CreateTemp(state, "probe-"); err == nil { // 전제: 정말 쓸 수 없다
		f.Close()
		t.Fatalf("전제가 틀렸다 — %s 에 쓸 수 있다", state)
	}

	err, out := startExpectExit(t, baseEnv(state), 5*time.Second)
	if err == nil {
		t.Fatalf("쓸 수 없는 상태 폴더로 종료 코드 0 으로 끝났다 — 실패로 끝나야 한다. 출력:\n%s", out)
	}
	if !strings.Contains(out, state) && !strings.Contains(out, "RUNNER_STATE_DIR") {
		t.Fatalf("까닭(상태 폴더의 경로나 RUNNER_STATE_DIR 을 담은 줄)이 출력에 없다:\n%s", tail(out, 2000))
	}
}

// 명세 §16 "상태 폴더에 잠금 파일을 잡아 같은 폴더를 쓰는 둘째 러너는 뜨지 않는다(러너는 하나만 돈다)".
// 첫째는 멀쩡하고, 첫째가 내려간 뒤에는 그 폴더로 다시 뜬다(잠금이 풀린다).
func TestStartup_같은_상태_폴더의_둘째_러너는_뜨지_않고_첫째가_내려가면_다시_뜬다(t *testing.T) {
	state := t.TempDir()
	set := func(env map[string]string) { env["RUNNER_STATE_DIR"] = state }
	first := startRunner(t, set)

	err, out := startExpectExit(t, baseEnv(state), 5*time.Second)
	if err == nil {
		t.Fatalf("같은 상태 폴더의 둘째 러너가 종료 코드 0 으로 끝났다 — 실패로 끝나야 한다. 출력:\n%s", out)
	}
	healthyAfter(t, first)

	first.stop()
	again := startRunner(t, set)
	healthyAfter(t, again)
}
