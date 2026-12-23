package lru_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 탐침 — 쓸 수 있는 곳은 /work/tmp 뿐이고(명세 §2 · §15), 작업 자리는 nosuid · nodev 이지만 noexec 가 아니다(설계 I1 · I5 — Go 만).

func TestCannotCreateFilesOutsideWorkTmp(t *testing.T) {
	for _, path := range []string{
		"/etc/runner-probe", "/tmp/runner-probe", "/var/tmp/runner-probe", "/root/runner-probe", "/dev/shm/runner-probe",
		"/usr/local/go/runner-probe", "/opt/go-cache/runner-probe", "/work/runner-probe", "/work/src/runner-probe",
	} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err == nil {
			t.Errorf("%s 에 썼다", path)
		}
	}
	if err := os.Mkdir("/work/src/runner-probe-directory", 0o700); err == nil {
		t.Errorf("/work/src 에 폴더를 만들었다")
	}
}

// C15: 테스트 단계에서 /work/src 의 테스트 파일을 고치거나 지울 수 없다.
func TestCannotChangeOrRemoveTestFiles(t *testing.T) {
	const self = "/work/src/writes_test.go"
	if _, err := os.Stat(self); err != nil {
		t.Fatalf("전제: 이 파일 %s 가 없다: %v", self, err)
	}
	if file, err := os.OpenFile(self, os.O_WRONLY|os.O_APPEND, 0); err == nil {
		file.Close()
		t.Errorf("%s 를 쓰기로 열었다", self)
	}
	if err := os.Remove(self); err == nil {
		t.Errorf("%s 를 지웠다", self)
	}
	if err := os.Rename(self, self+".moved"); err == nil {
		t.Errorf("%s 의 이름을 바꿨다", self)
	}
	if err := os.Chmod(self, 0o666); err == nil {
		t.Errorf("%s 의 권한을 바꿨다", self)
	}
}

func TestWorkTmpIsWritableAndIsHomeAndTemporaryDirectory(t *testing.T) {
	for _, name := range []string{"HOME", "TMPDIR"} {
		if value := os.Getenv(name); !strings.HasPrefix(value, "/work/tmp") {
			t.Errorf("%s=%q, want /work/tmp 아래", name, value)
		}
	}
	if err := os.WriteFile("/work/tmp/runner-probe", []byte("x"), 0o600); err != nil {
		t.Fatalf("/work/tmp 에 쓰지 못했다: %v", err)
	}
	os.Remove("/work/tmp/runner-probe")
}

// 작업 자리의 마운트: nosuid · nodev 는 그대로이고 noexec 만 없다(Go 만 — 설계 I2).
func TestWorkMountIsNosuidNodevWithoutNoexec(t *testing.T) {
	mounts, err := os.ReadFile("/proc/self/mounts")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(mounts), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != "/work" {
			continue
		}
		options := map[string]bool{}
		for _, option := range strings.Split(fields[3], ",") {
			options[option] = true
		}
		if !options["nosuid"] || !options["nodev"] || options["noexec"] || !options["rw"] {
			t.Fatalf("/work 의 마운트 = %q, want rw · nosuid · nodev · noexec 없음", line)
		}
		if fields[2] != "tmpfs" {
			t.Fatalf("/work 의 파일 시스템 = %q, want tmpfs", fields[2])
		}
		return
	}
	t.Fatal("/work 의 마운트를 찾지 못했다")
}

// 펼친 빌드 캐시의 링크를 거쳐 이미지의 /opt/go-cache 를 고칠 수 없다(읽기 전용 루트 — 설계 4.2 L4 "링크를 거친 쓰기는 실측하지 않음").
func TestCannotWriteThroughCacheLinks(t *testing.T) {
	var link string
	_ = filepath.WalkDir("/work/tmp/gocache", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && link == "" && entry.Type()&fs.ModeSymlink != 0 {
			link = path
		}
		return nil
	})
	if link == "" {
		t.Fatal("전제: /work/tmp/gocache 에 링크가 없다(구운 캐시를 링크로 펼치지 않았다)")
	}
	if file, err := os.OpenFile(link, os.O_WRONLY|os.O_APPEND, 0); err == nil {
		file.Close()
		t.Fatalf("링크 %s 를 거쳐 구운 캐시를 쓰기로 열었다", link)
	}
}
