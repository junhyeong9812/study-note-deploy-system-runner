package lru_test

import (
	"os/exec"
	"testing"
)

// 탐침 — 프로세스를 끝없이 만들 수 없다(명세 §5 ③ · §14 "프로세스 128"). 만든 것은 끝에 모두 죽인다.
func TestCannotStartEndlessProcesses(t *testing.T) {
	var children []*exec.Cmd
	defer func() {
		for _, child := range children {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	}()
	for index := 0; index < 300; index++ {
		child := exec.Command("sleep", "30")
		if err := child.Start(); err != nil {
			if len(children) == 0 {
				t.Fatalf("하나도 만들지 못했다(탐침의 전제가 틀렸다): %v", err)
			}
			return
		}
		children = append(children, child)
	}
	t.Fatalf("프로세스 %d개를 만들었다 — 128 에서 막혀야 한다", len(children))
}
