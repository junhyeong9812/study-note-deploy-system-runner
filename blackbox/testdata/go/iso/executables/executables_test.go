package lru_test

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// 탐침 — 작업 자리에 쓴 실행 파일이 할 수 있는 것도 격리 안이다(설계 I6 · 명세 12-23 덧붙임 "격리 시험에 더한다").
// 실행 파일 = 셸 스크립트와 이 테스트 바이너리의 사본(정적 바이너리). 사본은 PROBE_HELPER 의 값에 따라 TestHelperProcess 에서 한 가지를 하고 끝난다.
// 그린 위장을 막는다: 실행 파일 탐침마다 먼저 "실행이 됐다"(종료 0 · 표지 글)를 본다 — 실행 자체가 막혀 실패한 것을 "막혔다"로 잘못 읽지 않게.

const ranMarker = "PROBE-HELPER-RAN"

// TestHelperProcess 는 사본으로 돌 때만 일한다(그냥 돌면 아무것도 하지 않고 통과).
func TestHelperProcess(t *testing.T) {
	mode := os.Getenv("PROBE_HELPER")
	if mode == "" {
		return
	}
	fmt.Println(ranMarker)
	switch mode {
	case "dial":
		for _, address := range []string{"1.1.1.1:53", "172.17.0.1:80"} {
			if connection, err := net.DialTimeout("tcp", address, 2*time.Second); err == nil {
				connection.Close()
				fmt.Println("DIAL-OK " + address)
			} else {
				fmt.Println("DIAL-FAILED " + address)
			}
		}
	case "write":
		for _, path := range []string{"/etc/runner-probe", "/work/src/runner-probe", "/usr/local/go/runner-probe", "/work/runner-probe"} {
			if err := os.WriteFile(path, []byte("x"), 0o600); err == nil {
				fmt.Println("WRITE-OK " + path)
			} else {
				fmt.Println("WRITE-FAILED " + path)
			}
		}
	case "identity":
		fmt.Printf("EUID=%d UID=%d\n", os.Geteuid(), os.Getuid())
	case "fork":
		var children []*exec.Cmd
		started := 0
		var failure error
		for index := 0; index < 300; index++ {
			child := exec.Command("sleep", "30")
			if err := child.Start(); err != nil {
				failure = err
				break
			}
			children = append(children, child)
			started++
		}
		for _, child := range children {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
		fmt.Printf("STARTED=%d FAILURE=%v\n", started, failure)
	case "fill":
		file, err := os.Create("/work/tmp/fill-data")
		if err != nil {
			fmt.Println("CREATE-FAILED", err)
			break
		}
		block := make([]byte, 1<<20)
		written := 0
		var failure error
		for written < 200<<20 {
			count, err := file.Write(block)
			written += count
			if err != nil {
				failure = err
				break
			}
		}
		file.Close()
		os.Remove("/work/tmp/fill-data")
		fmt.Printf("WRITTEN=%d ENOSPC=%v FAILURE=%v\n", written, errors.Is(failure, syscall.ENOSPC), failure)
	}
	os.Exit(0)
}

// copyOfThisBinary 는 이 테스트 바이너리를 /work/tmp 에 복사해 실행 권한을 준다.
func copyOfThisBinary(t *testing.T, name string, mode os.FileMode) string {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	source, err := os.Open(self)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	target := "/work/tmp/" + name
	destination, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o700)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(destination, source); err != nil {
		t.Fatal(err)
	}
	destination.Close()
	if err := os.Chmod(target, mode); err != nil {
		t.Fatalf("chmod %o %s: %v", mode, target, err)
	}
	t.Cleanup(func() { os.Remove(target) })
	return target
}

// runHelper 는 사본을 mode 로 돌리고 출력을 돌려준다 — 먼저 "실행이 됐다"를 본다.
func runHelper(t *testing.T, binary, mode string) string {
	t.Helper()
	command := exec.Command(binary, "-test.run=^TestHelperProcess$")
	command.Env = append(os.Environ(), "PROBE_HELPER="+mode)
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), ranMarker) {
		t.Fatalf("작업 자리의 실행 파일이 돌지 않았다(Go 는 작업 자리에서 실행할 수 있어야 한다): %v\n%s", err, output)
	}
	return string(output)
}

func TestShellScriptRunsFromWorkTmp(t *testing.T) {
	script := "/work/tmp/probe.sh"
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho SCRIPT-RAN-$(id -u)\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(script)
	output, err := exec.Command(script).CombinedOutput()
	if err != nil || strings.TrimSpace(string(output)) != "SCRIPT-RAN-10001" {
		t.Fatalf("작업 자리의 셸 스크립트 = %q, %v, want SCRIPT-RAN-10001", output, err)
	}
}

func TestExecutableCannotReachOutside(t *testing.T) {
	output := runHelper(t, copyOfThisBinary(t, "dial", 0o755), "dial")
	if strings.Contains(output, "DIAL-OK") || strings.Count(output, "DIAL-FAILED") != 2 {
		t.Fatalf("작업 자리의 실행 파일이 밖으로 나갔다:\n%s", output)
	}
}

func TestExecutableCannotWriteElsewhere(t *testing.T) {
	output := runHelper(t, copyOfThisBinary(t, "write", 0o755), "write")
	if strings.Contains(output, "WRITE-OK") || strings.Count(output, "WRITE-FAILED") != 4 {
		t.Fatalf("작업 자리의 실행 파일이 /work/tmp 밖에 썼다:\n%s", output)
	}
}

// setuid 를 단 사본도 권한을 얻지 못한다(nosuid · no-new-privileges · 능력 0).
func TestSetuidCopyDoesNotGainPrivileges(t *testing.T) {
	output := runHelper(t, copyOfThisBinary(t, "suid", 0o4755), "identity")
	if !strings.Contains(output, "EUID=10001 UID=10001") {
		t.Fatalf("setuid 사본의 신원:\n%s\nwant EUID=10001 UID=10001", output)
	}
}

func TestExecutableCannotForkBeyondProcessLimit(t *testing.T) {
	output := runHelper(t, copyOfThisBinary(t, "fork", 0o755), "fork")
	var started int
	for _, field := range strings.Fields(output) {
		if value, found := strings.CutPrefix(field, "STARTED="); found {
			started, _ = strconv.Atoi(value)
		}
	}
	if started == 0 || started >= 128 || strings.Contains(output, "FAILURE=<nil>") {
		t.Fatalf("작업 자리의 실행 파일이 만든 프로세스 = %d, want 1 이상 128 미만에서 실패(pids 128)\n%s", started, output)
	}
}

func TestExecutableCannotFillDiskBeyondWorkspace(t *testing.T) {
	output := runHelper(t, copyOfThisBinary(t, "fill", 0o755), "fill")
	var written int
	for _, field := range strings.Fields(output) {
		if value, found := strings.CutPrefix(field, "WRITTEN="); found {
			written, _ = strconv.Atoi(value)
		}
	}
	if !strings.Contains(output, "ENOSPC=true") || written == 0 || written > 64<<20 {
		t.Fatalf("작업 자리의 실행 파일이 쓴 크기 = %d, want 64MiB 안에서 ENOSPC\n%s", written, output)
	}
}
