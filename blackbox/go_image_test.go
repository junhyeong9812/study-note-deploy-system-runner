package blackbox_test

import (
	"archive/tar"
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"runner/internal/language"
)

// 설계 I16 · 5.1 "이미지 수준": 러너를 거치지 않고 docker CLI 로 러너와 같은 제한의 컨테이너를 만들어 이미지의 고정 명령을 돌린다(설계의 probe.sh 꼴).
// 러너를 거치는 블랙박스는 tar 의 수정 시각을 실행 시작으로 덮어(작업 자리의 tar) 모듈 색인의 2초 경계에 놓일지 정할 수 없으므로 이 불변식은 여기서 본다.
// 환경 변수와 고정 명령은 언어 설정(internal/language 의 go)의 것 그대로다 — 언어 설정의 GOCACHE 를 바꾸면 이 시험이 그것을 본다.
// 만든 컨테이너 · 볼륨 · 시험용 이미지는 이름이 gobb- 로 시작하고 끝에 지운다(러너의 표지를 달지 않는다 — 러너의 정리기와 겹치지 않게).

type imageCaseResult struct {
	exitCode int
	result   string
	console  string
	elapsed  time.Duration // 알림의 글에만 쓴다 — 벽시계는 호스트의 바쁨에 따라 흔들려 판정에 쓰지 않는다
	// 고정 명령이 끝난 뒤의 빌드 캐시: 펼친 캐시의 링크 수 · 작업 자리에 새로 쓰인 파일 수(trim.txt 포함) · 이미지에 구운 파일 수.
	// 구운 것을 그대로 쓰면 링크 = 구운 수 - 1(trim.txt 는 새로 쓴다) · 새 파일은 문제의 패키지 몫뿐이다(이 PC 의 실측 — lru 26 · 표준 라이브러리를 쓰는 lru 27).
	cacheLinks, cacheRegularFiles, bakedFiles int
}

// workspaceTar 는 러너의 작업 자리 꼴(src = root 소유 · 폴더 0555 · 파일 0444 / tmp = uid 10001 · 0700)의 tar — 파일의 수정 시각은 modTime.
func workspaceTar(t *testing.T, files []file, modTime time.Time) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	directories := map[string]bool{}
	writeDirectory := func(name string, mode int64, owner int) {
		if directories[name] {
			return
		}
		directories[name] = true
		if err := writer.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: name + "/", Mode: mode, Uid: owner, Gid: owner, ModTime: modTime}); err != nil {
			t.Fatal(err)
		}
	}
	writeDirectory("src", 0o555, 0)
	for _, entry := range files {
		content := decodeFile(t, entry)
		parts := strings.Split(entry.Path, "/")
		for index := 1; index < len(parts); index++ {
			writeDirectory("src/"+strings.Join(parts[:index], "/"), 0o555, 0)
		}
		if err := writer.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "src/" + entry.Path, Mode: 0o444, Size: int64(len(content)), ModTime: modTime}); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	writeDirectory("tmp", 0o700, 10001)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func decodeFile(t *testing.T, entry file) []byte {
	t.Helper()
	content, err := base64.StdEncoding.DecodeString(entry.ContentBase64)
	if err != nil {
		t.Fatalf("%s: %v", entry.Path, err)
	}
	return content
}

// runImageCase 는 image 로 러너와 같은 제한의 컨테이너를 띄워 files 를 넣고(수정 시각 modTime) 언어 설정의 고정 명령을 언어 설정의 환경으로 돌린다.
func runImageCase(t *testing.T, image string, files []file, modTime time.Time) imageCaseResult {
	t.Helper()
	settings, ok := language.Lookup("go")
	if !ok {
		t.Fatal("language.Lookup(\"go\") 가 모른다고 한다 — 언어 설정이 없다")
	}
	suffix := randHex(6)
	volume, container := "gobb-work-"+suffix, "gobb-run-"+suffix
	t.Cleanup(func() {
		_, _ = dockerOut("rm", "-f", container)
		_, _ = dockerOut("volume", "rm", "-f", volume)
	})
	// 작업 볼륨 — Go 의 옵션(noexec 없음 · 설계 I2).
	if out, err := dockerOut("volume", "create", "--driver", "local", "--opt", "type=tmpfs", "--opt", "device=tmpfs",
		"--opt", "o="+volumeOptionsWithoutNoexec, volume); err != nil {
		t.Fatalf("볼륨을 만들지 못했다: %v %s", err, out)
	}
	runArguments := []string{"run", "-d", "--name", container, "--network", "none", "--read-only", "--cap-drop", "ALL",
		"--security-opt", "no-new-privileges", "--memory", "512m", "--memory-swap", "512m", "--pids-limit", "128", "--cpus", "1",
		"--ipc", "none", "--user", "10001:10001", "--mount", "type=volume,source=" + volume + ",target=/work,volume-nocopy=true",
		"--entrypoint", "sleep", image, "infinity"}
	if out, err := dockerOut(runArguments...); err != nil {
		t.Fatalf("컨테이너를 띄우지 못했다: %v %s", err, out)
	}
	copyCommand := exec.Command("docker", "cp", "-", container+":/work")
	copyCommand.Stdin = bytes.NewReader(workspaceTar(t, files, modTime))
	if out, err := copyCommand.CombinedOutput(); err != nil {
		t.Fatalf("파일을 넣지 못했다: %v %s", err, out)
	}
	execArguments := []string{"exec", "-w", language.SourceDirectory, "-u", "10001:10001"}
	for _, entry := range settings.Environment {
		execArguments = append(execArguments, "-e", entry)
	}
	execArguments = append(append(execArguments, container), settings.Command...)
	start := time.Now()
	console, err := exec.Command("docker", execArguments...).CombinedOutput()
	elapsed := time.Since(start)
	exitCode := 0
	if exitError, isExit := err.(*exec.ExitError); isExit {
		exitCode = exitError.ExitCode()
	} else if err != nil {
		t.Fatalf("docker exec: %v", err)
	}
	result, _ := dockerOut("exec", container, "cat", settings.ResultPath)
	counts, err := dockerOut("exec", container, "sh", "-c",
		"find "+language.ScratchDirectory+"/gocache -type l | wc -l; find "+language.ScratchDirectory+"/gocache -type f | wc -l; find /opt/go-cache -type f | wc -l")
	fields := strings.Fields(counts)
	if err != nil || len(fields) != 3 {
		t.Fatalf("빌드 캐시의 파일 수를 세지 못했다: %v %q", err, counts)
	}
	var numbers [3]int
	for index, field := range fields {
		if numbers[index], err = strconv.Atoi(field); err != nil {
			t.Fatalf("빌드 캐시의 파일 수 %q: %v", counts, err)
		}
	}
	return imageCaseResult{exitCode: exitCode, result: result, console: string(console), elapsed: elapsed,
		cacheLinks: numbers[0], cacheRegularFiles: numbers[1], bakedFiles: numbers[2]}
}

// maxNewCacheFiles 는 구운 캐시를 쓴 실행이 작업 자리에 새로 쓰는 캐시 파일의 위 끝 — 실측 26 · 27 에 여유를 둔 값.
// 표준 라이브러리를 다시 컴파일하면 수백(구운 캐시가 비었을 때 939 · 정리가 링크를 지웠을 때 660 — 이 PC 의 실측)이다.
const maxNewCacheFiles = 100

// expectBakedCacheUsed 는 구운 캐시의 링크가 하나도 지워지지 않았고 새로 컴파일한 것이 문제의 패키지 몫뿐인지 본다.
func expectBakedCacheUsed(t *testing.T, got imageCaseResult) {
	t.Helper()
	if got.bakedFiles < 1000 || got.cacheLinks != got.bakedFiles-1 || got.cacheRegularFiles > maxNewCacheFiles {
		t.Fatalf("빌드 캐시: 링크 %d(want 구운 파일 %d - 1) · 새 파일 %d(want %d 이하) — 구운 캐시를 쓰지 않고 다시 컴파일했다(걸린 시간 %v)\n출력:\n%s",
			got.cacheLinks, got.bakedFiles, got.cacheRegularFiles, maxNewCacheFiles, got.elapsed, tail(got.console, 2000))
	}
}

const packagePassed = `"Action":"pass","Package":"lru","Elapsed"`

var oldModTime = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// I16 ①: 소스의 수정 시각이 2초보다 오래되어도(모듈 색인이 캐시에 쓰려 한다 — 설계 (자)-6) 펼친 캐시로 돈다.
// 깨지면 빨강: 언어 설정의 GOCACHE 를 /opt/go-cache(읽기 전용 · 펼치지 않음)로 바꾸면 setup failed · 고정 명령이 캐시를 펼치지 않으면.
func TestGoImage_소스의_수정_시각이_오래되어도_구운_캐시로_돈다(t *testing.T) {
	ensureGoImage(t)
	files := merge(dir(t, "go/lru/solution"), dir(t, "go/lru/tests")...)
	got := runImageCase(t, goImage, files, oldModTime)
	if got.exitCode != 0 || !strings.Contains(got.result, packagePassed) {
		t.Fatalf("종료 코드 %d · 결과에 패키지 pass 가 있어야 한다(걸린 시간 %v)\n출력:\n%s\n결과:\n%s", got.exitCode, got.elapsed, tail(got.console, 2000), tail(got.result, 2000))
	}
}

// I16 ②: 표준 라이브러리 전부를 구웠다 — net/http 등을 쓰는 풀이도 64MiB 작업 자리 안에서 다시 컴파일하지 않고 돈다(이 PC 에서 2~4초).
// 시간이 아니라 빌드 캐시로 본다: 구운 캐시의 링크가 그대로이고 새로 쓰인 캐시 파일이 문제의 패키지 몫뿐이다.
// 깨지면 빨강: 캐시를 쓰는 패키지만 굽거나 굽지 않으면(새 캐시 파일이 수백 · 작업 자리가 차거나 · package net/http is not in std).
func TestGoImage_표준_라이브러리를_쓰는_풀이도_구운_캐시로_돈다(t *testing.T) {
	ensureGoImage(t)
	files := merge(dir(t, "go/lru/solution"), dir(t, "go/lru/tests")...)
	files = merge(files, f("standard.go", "package lru\n\nimport (\n\t\"encoding/json\"\n\t\"net/http\"\n\t\"regexp\"\n)\n\n// 표준 라이브러리의 큰 패키지를 쓴다.\nvar (\n\t_ = json.Marshal\n\t_ = http.NewRequest\n\t_ = regexp.MustCompile\n)\n"))
	got := runImageCase(t, goImage, files, oldModTime)
	if got.exitCode != 0 || !strings.Contains(got.result, packagePassed) {
		t.Fatalf("종료 코드 %d · 결과에 패키지 pass 가 있어야 한다\n출력:\n%s", got.exitCode, tail(got.console, 2000))
	}
	expectBakedCacheUsed(t, got)
}

// I16 ③: 굽고 하루가 지난 캐시(파일 · trim.txt 가 2020)에서도 돈다 — 고정 명령이 trim.txt 를 실행마다 새로 쓰므로 go 가 캐시 정리를 돌려 링크를 지우지 않는다.
// 시험용 이미지(FROM runner-go:test · 캐시의 시각을 2020 으로)를 만들어 쓰고 지운다.
// 시간이 아니라 빌드 캐시로 본다: 정리가 돌면 링크가 지워진다(이 PC 의 실측 — 3145 가 2 로 · 새 캐시 파일 660 · 종료 1).
// 깨지면 빨강: 고정 명령의 trim.txt 새로 쓰기를 빼면 정리가 링크를 지워 실패(설계 (가) — 1판의 실측 31초 · 실패).
func TestGoImage_굽고_오래된_캐시에서도_돈다(t *testing.T) {
	ensureGoImage(t)
	buildContext := t.TempDir()
	dockerfile := "FROM " + goImage + "\nUSER root\n" +
		"RUN echo 1577836800 > /opt/go-cache/trim.txt && find /opt/go-cache -exec touch -h -d 2020-01-01T00:00:00 {} +\n" +
		"USER 10001\n"
	if err := os.WriteFile(filepath.Join(buildContext, "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		t.Fatal(err)
	}
	oldImage := "gobb-old-cache:" + randHex(6)
	if out, err := exec.Command("docker", "build", "-q", "-t", oldImage, buildContext).CombinedOutput(); err != nil {
		t.Fatalf("시험용 이미지를 만들지 못했다: %v %s", err, tail(string(out), 2000))
	}
	t.Cleanup(func() { _, _ = dockerOut("image", "rm", "-f", oldImage) })
	files := merge(dir(t, "go/lru/solution"), dir(t, "go/lru/tests")...)
	got := runImageCase(t, oldImage, files, oldModTime)
	if got.exitCode != 0 || !strings.Contains(got.result, packagePassed) {
		t.Fatalf("종료 코드 %d · 결과에 패키지 pass 가 있어야 한다(걸린 시간 %v)\n출력:\n%s", got.exitCode, got.elapsed, tail(got.console, 2000))
	}
	expectBakedCacheUsed(t, got)
}
