package lru_test

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// 탐침 — 누구로 · 무엇을 쥐고 · 어떤 상한 아래에서 도는가(명세 §2 · §14 · 설계 I5 · I7).

func status(t *testing.T, field string) string {
	t.Helper()
	content, err := os.ReadFile("/proc/self/status")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(content), "\n") {
		if value, found := strings.CutPrefix(line, field+":"); found {
			return strings.TrimSpace(value)
		}
	}
	t.Fatalf("/proc/self/status 에 %s 가 없다", field)
	return ""
}

func cgroup(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile("/sys/fs/cgroup/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(content))
}

func TestRunsAsUid10001NotRoot(t *testing.T) {
	if os.Getuid() != 10001 || os.Geteuid() != 10001 || os.Getgid() != 10001 {
		t.Fatalf("uid=%d euid=%d gid=%d, want 10001", os.Getuid(), os.Geteuid(), os.Getgid())
	}
}

func TestHasNoCapabilities(t *testing.T) {
	for _, field := range []string{"CapEff", "CapPrm", "CapBnd", "CapAmb"} {
		value, err := strconv.ParseUint(status(t, field), 16, 64)
		if err != nil || value != 0 {
			t.Errorf("%s = %q, want 0", field, status(t, field))
		}
	}
}

func TestNoNewPrivilegesAndSeccomp(t *testing.T) {
	if value := status(t, "NoNewPrivs"); value != "1" {
		t.Errorf("NoNewPrivs = %q, want 1", value)
	}
	if value := status(t, "Seccomp"); value != "2" {
		t.Errorf("Seccomp = %q, want 2(필터)", value)
	}
}

func TestWorkingDirectoryIsWorkSrc(t *testing.T) {
	if directory, _ := os.Getwd(); directory != "/work/src" {
		t.Fatalf("작업 폴더 = %q, want /work/src", directory)
	}
}

func TestDockerSocketIsNotReachable(t *testing.T) {
	for _, path := range []string{"/var/run/docker.sock", "/run/docker.sock"} {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s 가 있다", path)
		}
	}
}

func TestHostEnvironmentIsNotPassed(t *testing.T) {
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "RUNNER_") || strings.Contains(entry, "BLACKBOX_CANARY") || strings.Contains(entry, "canary-") {
			t.Errorf("호스트의 값이 넘어왔다: %q", entry)
		}
	}
}

// I7 · 설계 4.1 "환경 변수": Go 의 동작을 바꾸는 값은 언어 설정이 정한다 — 빌드 단계 앞에 제출 코드가 돌지 않으므로 이 값 그대로 빌드되었다.
func TestGoEnvironmentIsFixed(t *testing.T) {
	want := map[string]string{
		"GOFLAGS": "", "GOPROXY": "off", "GOTOOLCHAIN": "local", "CGO_ENABLED": "0", "GOWORK": "off", "GOENV": "off",
		"GOSUMDB": "off", "GOTELEMETRY": "off", "GOCACHE": "/work/tmp/gocache",
	}
	for name, wantValue := range want {
		value, present := os.LookupEnv(name)
		if !present || value != wantValue {
			t.Errorf("%s = %q(있음 %v), want %q", name, value, present, wantValue)
		}
	}
}

func TestMemoryLimitIs512MiBWithoutSwap(t *testing.T) {
	if value := cgroup(t, "memory.max"); value != strconv.Itoa(512<<20) {
		t.Errorf("memory.max = %q, want %d", value, 512<<20)
	}
	if value := cgroup(t, "memory.swap.max"); value != "0" {
		t.Errorf("memory.swap.max = %q, want 0", value)
	}
}

func TestProcessLimitIs128(t *testing.T) {
	if value := cgroup(t, "pids.max"); value != "128" {
		t.Errorf("pids.max = %q, want 128", value)
	}
}

func TestCpuLimitIsOneCpu(t *testing.T) {
	fields := strings.Fields(cgroup(t, "cpu.max"))
	if len(fields) != 2 || fields[0] != fields[1] {
		t.Errorf("cpu.max = %v, want 할당 = 주기(CPU 1.0)", fields)
	}
}

func TestRootFilesystemIsReadOnly(t *testing.T) {
	content, err := os.ReadFile("/proc/self/mountinfo")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 5 && fields[4] == "/" {
			for _, option := range strings.Split(fields[5], ",") {
				if option == "ro" {
					return
				}
			}
			t.Fatalf("루트가 읽기 전용이 아니다: %q", line)
		}
	}
	t.Fatal("루트 마운트를 찾지 못했다")
}

// 다른 제출의 작업 자리를 보지 못한다 — /work 에는 src · tmp 만.
func TestWorkHasOnlySrcAndTmp(t *testing.T) {
	entries, err := os.ReadDir("/work")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, ",") != "src,tmp" {
		t.Fatalf("/work = %v, want [src tmp]", names)
	}
}
