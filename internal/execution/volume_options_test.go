package execution

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"runner/internal/engine"
	"runner/internal/language"
	"runner/internal/submission"
)

// 설계 p7-5a-go-design.md(2판) I1 · I2 · I3 · Q1 · 5.1 의 "가짜 엔진의 단위": 작업 볼륨의 옵션은 한 곳에서 만들고, 볼륨 만들기(DriverOpts)와
// 컨테이너의 마운트(VolumeOptions.DriverConfig — Name "local")가 같은 값을 쓴다 — 엔진이 볼륨을 다시 만들어도 같은 옵션이다.
// noexec 는 언어 설정의 칸(RunsWorkspaceExecutables) 하나로만 갈린다 — Go 와 Rust(P7-5b)만 없다. 다섯 언어의 옵션은 글자까지 지금 그대로다.
// 이 파일은 지금 있는 이름만 쓴다(구현 전에도 컴파일된다 — 구현 전에는 go 가 Names() 에 없고 DriverConfig 가 없어 빨강).
//
// Run 을 거쳐 본다 — 옵션을 만드는 함수만 보는 단위로는 "Run 이 칸을 넘기지 않음"과 "마운트에 싣지 않음"을 잡지 못한다(설계 5.1).
// 가짜 엔진은 볼륨 만들기와 컨테이너 만들기의 몸을 적어 두고, 컨테이너 만들기에 500 으로 답해 Run 을 거기서 끝낸다(지우기에는 404).

const (
	optionsWithoutNoexec = "size=64m,mode=0755,uid=0,gid=0,nosuid,nodev"
	optionsWithNoexec    = "size=64m,mode=0755,uid=0,gid=0,nosuid,nodev,noexec"
)

// recordingEngine 은 유닉스 소켓으로 듣는 가짜 엔진.
type recordingEngine struct {
	mutex           sync.Mutex
	volumeBodies    []map[string]any
	containerBodies []map[string]any
	unexpectedCalls []string
}

func (fake *recordingEngine) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	path := request.URL.Path
	raw, _ := io.ReadAll(request.Body)
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	switch {
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/volumes/create"):
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		fake.volumeBodies = append(fake.volumeBodies, body)
		writer.WriteHeader(http.StatusCreated)
		_, _ = writer.Write([]byte(`{}`))
	case request.Method == http.MethodPost && strings.HasSuffix(path, "/containers/create"):
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		fake.containerBodies = append(fake.containerBodies, body)
		writer.WriteHeader(http.StatusInternalServerError)
		_, _ = writer.Write([]byte(`{"message":"가짜 엔진: 컨테이너 만들기는 여기서 끝낸다"}`))
	case request.Method == http.MethodDelete:
		writer.WriteHeader(http.StatusNotFound)
		_, _ = writer.Write([]byte(`{"message":"없음"}`))
	default:
		fake.unexpectedCalls = append(fake.unexpectedCalls, request.Method+" "+path)
		writer.WriteHeader(http.StatusNotFound)
		_, _ = writer.Write([]byte(`{"message":"가짜 엔진이 모르는 요청"}`))
	}
}

// startRecordingEngine 은 가짜 엔진을 띄운다. 소켓 경로는 108바이트 한도 때문에 짧은 임시 폴더에 둔다(t.TempDir 는 길 수 있다).
func startRecordingEngine(t *testing.T) (*recordingEngine, string) {
	t.Helper()
	directory, err := os.MkdirTemp("", "vol-")
	if err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(directory, "e.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	fake := &recordingEngine{}
	server := &http.Server{Handler: fake}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		_ = server.Close()
		_ = os.RemoveAll(directory)
	})
	return fake, socket
}

// runOnRecordingEngine 은 언어 languageName 의 작은 제출을 가짜 엔진 위에서 Run 하고, 엔진이 받은 볼륨 만들기 · 컨테이너 만들기의 몸을 돌려준다.
func runOnRecordingEngine(t *testing.T, languageName string) (volumeBody, containerBody map[string]any) {
	t.Helper()
	fake, socket := startRecordingEngine(t)
	client := engine.New(socket)
	images := map[string]string{}
	for _, name := range []string{"python", "javascript", "typescript", "java", "kotlin", "go", "rust"} {
		images[name] = "runner-" + name + ":fake"
	}
	executor := &Executor{
		Engine:  client,
		Images:  images,
		Cleaner: &Cleaner{Engine: client, Logger: log.New(io.Discard, "", 0), Now: time.Now},
		Now:     time.Now,
	}
	parsed := &submission.Submission{
		Mode: submission.ModeBaseline, Language: languageName, TimeLimitSeconds: 5,
		Files: []submission.File{{Path: "answer.txt", Content: []byte("1\n")}},
		Tests: []submission.File{{Path: "check.txt", Content: []byte("1\n")}},
	}
	executor.Run(context.Background(), parsed)

	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if len(fake.unexpectedCalls) != 0 {
		t.Logf("가짜 엔진이 모르는 요청: %v", fake.unexpectedCalls)
	}
	if len(fake.volumeBodies) != 1 || len(fake.containerBodies) != 1 {
		t.Fatalf("볼륨 만들기 %d번 · 컨테이너 만들기 %d번, want 1 · 1", len(fake.volumeBodies), len(fake.containerBodies))
	}
	return fake.volumeBodies[0], fake.containerBodies[0]
}

// mountVolumeOptions 는 컨테이너 만들기의 몸에서 HostConfig.Mounts[0].VolumeOptions.
func mountVolumeOptions(t *testing.T, containerBody map[string]any) map[string]any {
	t.Helper()
	hostConfiguration, _ := containerBody["HostConfig"].(map[string]any)
	mounts, _ := hostConfiguration["Mounts"].([]any)
	if len(mounts) != 1 {
		t.Fatalf("Mounts = %v, want 하나", hostConfiguration["Mounts"])
	}
	mount, _ := mounts[0].(map[string]any)
	if mount["Type"] != "volume" || mount["Target"] != "/work" {
		t.Fatalf("마운트 = %v, want Type volume · Target /work", mount)
	}
	volumeOptions, _ := mount["VolumeOptions"].(map[string]any)
	if volumeOptions == nil {
		t.Fatalf("마운트에 VolumeOptions 가 없다: %v", mount)
	}
	return volumeOptions
}

// 깨지면 빨강: ③ workVolumeDriverOptions 가 Go · Rust 에도 noexec 를 붙이거나 Run 이 칸을 넘기지 않으면(늘 거짓) go · rust 의 o · 다섯 언어 하나에서
// noexec 를 빼면 그 언어의 o · ② 마운트에 DriverConfig 를 싣지 않거나 볼륨과 다른 값을 실으면 DriverConfig · ④ NoCopy · Labels 를 바꾸면.
func TestRun_작업_볼륨의_옵션은_언어_설정의_칸으로만_갈리고_볼륨과_마운트가_같은_값을_쓴다(t *testing.T) {
	want := map[string]string{
		"python":     optionsWithNoexec,
		"javascript": optionsWithNoexec,
		"typescript": optionsWithNoexec,
		"java":       optionsWithNoexec,
		"kotlin":     optionsWithNoexec,
		"go":         optionsWithoutNoexec,
		"rust":       optionsWithoutNoexec,
	}
	// 일곱 언어 = 러너가 아는 언어 전부(I1 — 새 언어가 생기면 이 표에 그 옵션을 적어야 한다).
	if names, wantNames := language.Names(), []string{"go", "java", "javascript", "kotlin", "python", "rust", "typescript"}; !reflect.DeepEqual(names, wantNames) {
		t.Errorf("language.Names() = %v, want %v", names, wantNames)
	}
	for _, languageName := range []string{"python", "javascript", "typescript", "java", "kotlin", "go", "rust"} {
		t.Run(languageName, func(t *testing.T) {
			volumeBody, containerBody := runOnRecordingEngine(t, languageName)
			wantOptions := map[string]any{"type": "tmpfs", "device": "tmpfs", "o": want[languageName]}

			// ① 볼륨 만들기의 DriverOpts.
			if volumeBody["Driver"] != "local" {
				t.Errorf("볼륨의 Driver = %v, want local", volumeBody["Driver"])
			}
			if !reflect.DeepEqual(volumeBody["DriverOpts"], wantOptions) {
				t.Errorf("볼륨의 DriverOpts = %v\nwant %v", volumeBody["DriverOpts"], wantOptions)
			}

			volumeOptions := mountVolumeOptions(t, containerBody)
			// ② 마운트의 DriverConfig = {Name: local, Options: ①과 같은 맵}.
			driverConfiguration, _ := volumeOptions["DriverConfig"].(map[string]any)
			if driverConfiguration == nil {
				t.Fatalf("마운트의 VolumeOptions 에 DriverConfig 가 없다(엔진이 다시 만드는 볼륨이 옵션 없는 기본 볼륨이 된다): %v", volumeOptions)
			}
			if driverConfiguration["Name"] != "local" {
				t.Errorf("DriverConfig.Name = %v, want local", driverConfiguration["Name"])
			}
			if !reflect.DeepEqual(driverConfiguration["Options"], volumeBody["DriverOpts"]) {
				t.Errorf("DriverConfig.Options = %v, 볼륨의 DriverOpts = %v — 같아야 한다", driverConfiguration["Options"], volumeBody["DriverOpts"])
			}
			// ③ o 의 글자(①에서 이미 맵 전체로 본다 — 실패의 글을 짧게 하려고 따로 한 번 더).
			if options, _ := driverConfiguration["Options"].(map[string]any); options["o"] != want[languageName] {
				t.Errorf("o = %v, want %q", options["o"], want[languageName])
			}
			// ④ 표지(엔진이 다시 만든 볼륨에도 붙는다 — I4)와 NoCopy 는 그대로.
			if volumeOptions["NoCopy"] != true {
				t.Errorf("VolumeOptions.NoCopy = %v, want true", volumeOptions["NoCopy"])
			}
			labels, _ := volumeOptions["Labels"].(map[string]any)
			if labels[LabelOwner] != OwnerValue || labels[LabelCreated] == nil || !reflect.DeepEqual(labels, volumeBody["Labels"]) {
				t.Errorf("마운트의 Labels = %v, 볼륨의 Labels = %v — 러너의 표지가 둘 다 같게 붙어야 한다", labels, volumeBody["Labels"])
			}
		})
	}
}
