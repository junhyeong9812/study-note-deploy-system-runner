// Package blackbox_test 는 러너를 HTTP 로만 본다(명세 §14 · §15 — requirement-spec.md).
// 실행 파일과 이미지를 스스로 만들어 띄운다. Docker 가 없으면 건너뛰지 않고 실패한다.
package blackbox_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// ---------- 계약의 상수(TESTING.md "정한 것") ----------

const (
	testImage    = "runner-python:test"
	labelOwner   = "runner.owner"
	ownerValue   = "study-note-runner"
	labelCreated = "runner.created"
	pythonLang   = "python"
)

var (
	runnerBin      string
	moduleRoot     string
	dockerSocket   string
	sharedOnce     sync.Once
	sharedR        *runner
	sharedErr      error
	volumesAtStart map[string]bool
)

func TestMain(m *testing.M) {
	os.Exit(mainWithCode(m))
}

func mainWithCode(m *testing.M) int {
	wd, _ := os.Getwd()
	moduleRoot = filepath.Dir(wd)
	dockerSocket = os.Getenv("BLACKBOX_DOCKER_SOCKET")

	if out, err := exec.Command("docker", "version", "--format", "{{.Server.Version}}").CombinedOutput(); err != nil {
		fmt.Printf("FAIL: Docker 를 쓸 수 없다 — 이 테스트는 실제 Docker 가 필요하다(건너뛰지 않는다): %v %s\n", err, out)
		return 1
	}
	if err := ensureImage(); err != nil {
		fmt.Printf("FAIL: 이미지 %s 를 만들지 못했다: %v\n", testImage, err)
		return 1
	}
	tmp, err := os.MkdirTemp("", "runner-blackbox-")
	if err != nil {
		fmt.Println("FAIL:", err)
		return 1
	}
	defer os.RemoveAll(tmp)
	runnerBin = os.Getenv("RUNNER_BIN")
	if runnerBin == "" {
		runnerBin = filepath.Join(tmp, "runner")
		cmd := exec.Command("go", "build", "-o", runnerBin, "./cmd/runner")
		cmd.Dir = moduleRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Printf("FAIL: go build ./cmd/runner: %v\n%s\n", err, out)
			return 1
		}
	}
	volumesAtStart = listVolumes()

	code := m.Run()

	if sharedR != nil {
		sharedR.stop()
	}
	// 끝: 러너의 표지가 붙은 컨테이너가 0 이어야 한다.
	if left := ownContainers(); len(left) > 0 {
		fmt.Printf("FAIL: 테스트가 끝났는데 러너의 표지(%s=%s)가 붙은 컨테이너가 남았다: %v\n", labelOwner, ownerValue, left)
		removeRunnerNamed(left)
		code = 1
	}
	var newVols []string
	for v := range listVolumes() {
		if !volumesAtStart[v] {
			newVols = append(newVols, v)
		}
	}
	if len(newVols) > 0 {
		fmt.Printf("FAIL: 테스트 동안 생긴 볼륨이 남았다(지우지 않았다 — 직접 확인): %v\n", newVols)
		code = 1
	}
	return code
}

func ensureImage() error {
	if os.Getenv("BLACKBOX_REBUILD_IMAGE") == "" {
		if exec.Command("docker", "image", "inspect", testImage).Run() == nil {
			return nil
		}
	}
	out, err := exec.Command("docker", "build", "-q", "-t", testImage, filepath.Join(moduleRoot, "images", "python")).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, out)
	}
	return nil
}

// ---------- 러너 프로세스 ----------

type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type runner struct {
	addr     string
	secret   string
	settings string
	stateDir string
	env      map[string]string
	cmd      *exec.Cmd
	out      *syncBuf
	done     chan struct{}
	waitErr  error
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func freeAddr() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	defer ln.Close()
	return ln.Addr().String(), nil
}

// baseEnv 는 러너를 띄우는 §15 의 환경 변수(공유 러너와 따로 띄우는 러너가 같다).
func baseEnv(stateDir string) map[string]string {
	env := map[string]string{
		"RUNNER_SECRET":          "run-" + randHex(16),
		"RUNNER_SETTINGS_SECRET": "set-" + randHex(16),
		"RUNNER_IMAGE_PYTHON":    testImage,
		"RUNNER_STATE_DIR":       stateDir,
		"RUNNER_DAILY_LIMIT":     "0", // 0 은 끔(§15)
		// 컨테이너로 새면 안 되는 호스트의 값(탐침이 본다).
		"BLACKBOX_CANARY": "canary-" + randHex(8),
	}
	if dockerSocket != "" {
		env["RUNNER_DOCKER_SOCKET"] = dockerSocket
	}
	return env
}

// spawn 은 러너를 띄우고 /health 가 답하기를(200 이나 503 — 명세 §16: 엔진에 닿지 못하거나 이미지가 없으면 503 degraded) 기다린다.
// env 의 값이 ""이면 그 변수를 넘기지 않는다.
func spawn(env map[string]string) (*runner, error) {
	addr, err := freeAddr()
	if err != nil {
		return nil, err
	}
	if _, ok := env["RUNNER_ADDR"]; !ok {
		env["RUNNER_ADDR"] = addr
	}
	r := &runner{addr: env["RUNNER_ADDR"], secret: env["RUNNER_SECRET"], settings: env["RUNNER_SETTINGS_SECRET"], stateDir: env["RUNNER_STATE_DIR"], env: env, out: &syncBuf{}, done: make(chan struct{})}
	cmd := exec.Command(runnerBin)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME")}
	for k, v := range env {
		if v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	if m := os.Getenv("REF_MUT"); m != "" { // 고장 내기(참조 구현에서만 뜻이 있다)
		cmd.Env = append(cmd.Env, "REF_MUT="+m)
	}
	cmd.Stdout, cmd.Stderr = r.out, r.out
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	r.cmd = cmd
	go func() { r.waitErr = cmd.Wait(); close(r.done) }()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-r.done:
			return nil, fmt.Errorf("러너가 뜨자마자 끝났다(%v): %s", r.waitErr, tail(r.out.String(), 2000))
		default:
		}
		resp, err := http.Get("http://" + r.addr + "/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 || resp.StatusCode == 503 {
				return r, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	r.stop()
	return nil, fmt.Errorf("러너가 20초 안에 /health 에 200 · 503 을 내지 않았다: %s", tail(r.out.String(), 2000))
}

func (r *runner) stop() {
	if r.cmd == nil || r.cmd.Process == nil {
		return
	}
	select {
	case <-r.done:
		return
	default:
	}
	_ = r.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-r.done:
	case <-time.After(5 * time.Second):
		_ = r.cmd.Process.Kill()
		<-r.done
	}
}

func (r *runner) alive() bool {
	select {
	case <-r.done:
		return false
	default:
		return true
	}
}

// startRunner 는 이 테스트만의 러너를 띄운다(끝나면 내린다).
func startRunner(t *testing.T, mutate func(env map[string]string)) *runner {
	t.Helper()
	env := baseEnv(t.TempDir())
	if mutate != nil {
		mutate(env)
	}
	r, err := spawn(env)
	if err != nil {
		t.Fatalf("러너를 띄우지 못했다: %v", err)
	}
	t.Cleanup(r.stop)
	return r
}

// shared 는 대부분의 테스트가 함께 쓰는 러너(한 번만 띄운다).
func shared(t *testing.T) *runner {
	t.Helper()
	sharedOnce.Do(func() {
		dir, err := os.MkdirTemp("", "runner-blackbox-state-")
		if err != nil {
			sharedErr = err
			return
		}
		sharedR, sharedErr = spawn(baseEnv(dir))
	})
	if sharedErr != nil {
		t.Fatalf("공유 러너를 띄우지 못했다: %v", sharedErr)
	}
	if !sharedR.alive() {
		t.Fatalf("공유 러너가 죽어 있다: %v\n%s", sharedR.waitErr, tail(sharedR.out.String(), 3000))
	}
	return sharedR
}

func tail(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + s[len(s)-n:]
}

// vmHWM 은 러너 프로세스의 최대 상주 메모리(KB).
func (r *runner) vmHWM() int {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", r.cmd.Process.Pid))
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "VmHWM:") {
			f := strings.Fields(line)
			n, _ := strconv.Atoi(f[1])
			return n
		}
	}
	return -1
}

// ---------- 요청 · 응답 ----------

type file struct {
	Path          string `json:"path"`
	ContentBase64 string `json:"content_base64"`
}

func f(path, content string) file {
	return file{Path: path, ContentBase64: base64.StdEncoding.EncodeToString([]byte(content))}
}

type runReq struct {
	Mode     string
	Files    []file
	Tests    []file
	Expected []string // judge 일 때
	Limit    int      // 0 이면 30
}

func (q runReq) body() map[string]any {
	limit := q.Limit
	if limit == 0 {
		limit = 30
	}
	files, tests := q.Files, q.Tests
	if files == nil {
		files = []file{}
	}
	if tests == nil {
		tests = []file{}
	}
	b := map[string]any{"mode": q.Mode, "language": pythonLang, "time_limit_seconds": limit, "files": files, "tests": tests}
	if q.Expected != nil {
		b["expected_tests"] = q.Expected
	}
	return b
}

type testResult struct {
	Name            string   `json:"name"`
	Outcome         string   `json:"outcome"`
	Message         string   `json:"message"`
	DurationSeconds *float64 `json:"duration_seconds"`
}

type runResp struct {
	Status           string       `json:"status"`
	Reason           string       `json:"reason"`
	Tests            []testResult `json:"tests"`
	Output           string       `json:"output"`
	OutputTruncated  bool         `json:"output_truncated"`
	DurationSeconds  *float64     `json:"duration_seconds"`
	OverwrittenPaths []string     `json:"overwritten_paths"`
	RejectedPaths    []string     `json:"rejected_paths"`
	Runtime          string       `json:"runtime"`
	Notice           string       `json:"notice"`

	code   int
	raw    []byte
	header http.Header
}

func (r runResp) names() []string {
	var n []string
	for _, t := range r.Tests {
		n = append(n, t.Name)
	}
	sort.Strings(n)
	return n
}

func (r runResp) outcome(name string) string {
	for _, t := range r.Tests {
		if t.Name == name {
			return t.Outcome
		}
	}
	return "<없음>"
}

func (r runResp) String() string {
	return fmt.Sprintf("HTTP %d %s", r.code, tail(string(r.raw), 3000))
}

var httpClient = &http.Client{Timeout: 4 * time.Minute}

// postRaw 는 몸을 그대로 보낸다.
func (r *runner) postRaw(ctx context.Context, path string, body []byte, hdr map[string]string) (runResp, error) {
	req, err := http.NewRequestWithContext(ctx, "POST", "http://"+r.addr+path, bytes.NewReader(body))
	if err != nil {
		return runResp{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return runResp{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out runResp
	_ = json.Unmarshal(raw, &out)
	out.code, out.raw, out.header = resp.StatusCode, raw, resp.Header
	return out, nil
}

// send 는 비밀값을 붙여 /runs 에 보낸다.
func (r *runner) send(t *testing.T, body any) runResp {
	t.Helper()
	return r.sendWith(t, body, nil)
}

func (r *runner) sendWith(t *testing.T, body any, extra map[string]string) runResp {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	hdr := map[string]string{"X-Runner-Secret": r.secret}
	for k, v := range extra {
		hdr[k] = v
	}
	out, err := r.postRaw(context.Background(), "/runs", b, hdr)
	if err != nil {
		t.Fatalf("POST /runs: %v", err)
	}
	return out
}

func (r *runner) run(t *testing.T, q runReq) runResp {
	t.Helper()
	return r.send(t, q.body())
}

func (r *runner) get(t *testing.T, path string, hdr map[string]string) (int, map[string]any, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://"+r.addr+path, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return resp.StatusCode, m, resp.Header
}

func (r *runner) health(t *testing.T) map[string]any {
	t.Helper()
	code, m, _ := r.get(t, "/health", nil)
	if code != 200 {
		t.Fatalf("/health = %d", code)
	}
	return m
}

func num(v any) float64 {
	n, _ := v.(float64)
	return n
}

// expectStatus 는 상태와 HTTP 코드를 함께 본다.
func expectStatus(t *testing.T, got runResp, status string, code int) {
	t.Helper()
	if got.Status != status || got.code != code {
		t.Fatalf("status = %q (HTTP %d), want %q (HTTP %d)\n%s", got.Status, got.code, status, code, got)
	}
}

// healthyAfter 는 공격 뒤에 러너가 정상 요청에 답하는지 본다(명세 §5 "러너와 서버가 멀쩡").
func healthyAfter(t *testing.T, r *runner) {
	t.Helper()
	if !r.alive() {
		t.Fatalf("러너가 죽었다: %v\n%s", r.waitErr, tail(r.out.String(), 3000))
	}
	got := r.run(t, runReq{Mode: "baseline", Files: dir(t, "tiny/solution"), Tests: dir(t, "tiny/tests")})
	expectStatus(t, got, "passed", 200)
}

// ---------- testdata ----------

// dir 은 testdata/<rel> 아래의 파일을 상대 경로로 읽는다.
func dir(t *testing.T, rel string) []file {
	t.Helper()
	root := filepath.Join("testdata", rel)
	var out []file
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		relp, _ := filepath.Rel(root, p)
		out = append(out, file{Path: filepath.ToSlash(relp), ContentBase64: base64.StdEncoding.EncodeToString(b)})
		return nil
	})
	if err != nil {
		t.Fatalf("testdata %s: %v", rel, err)
	}
	return out
}

// merge 는 base 위에 over 를 얹는다(같은 경로는 over 가 이긴다).
func merge(base []file, over ...file) []file {
	m := map[string]file{}
	for _, x := range base {
		m[x.Path] = x
	}
	for _, x := range over {
		m[x.Path] = x
	}
	var out []file
	for _, x := range m {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// ---------- Docker 로 센다 ----------

func dockerOut(args ...string) (string, error) {
	out, err := exec.Command("docker", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// ownContainers 는 러너의 표지가 붙은 컨테이너(멈춘 것 포함)의 ID.
func ownContainers() []string {
	out, err := dockerOut("ps", "-aq", "--no-trunc", "--filter", "label="+labelOwner+"="+ownerValue)
	if err != nil || out == "" {
		return nil
	}
	return strings.Fields(out)
}

func removeRunnerNamed(ids []string) {
	for _, id := range ids {
		name, err := dockerOut("inspect", "--format", "{{.Name}}", id)
		if err == nil && strings.HasPrefix(strings.TrimPrefix(name, "/"), "runner-") {
			_, _ = dockerOut("rm", "-f", "-v", id)
		}
	}
}

func listVolumes() map[string]bool {
	out, _ := dockerOut("volume", "ls", "-q")
	m := map[string]bool{}
	for _, v := range strings.Fields(out) {
		m[v] = true
	}
	return m
}

// waitNoOwnContainers 는 러너의 표지가 붙은 컨테이너가 0 이 되기를 기다린다.
func waitNoOwnContainers(t *testing.T, within time.Duration) {
	t.Helper()
	deadline := time.Now().Add(within)
	for {
		left := ownContainers()
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("러너의 컨테이너가 %v 뒤에도 남았다: %v", within, left)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func dockerTime(t time.Time) string {
	return fmt.Sprintf("%d.%09d", t.Unix(), t.Nanosecond())
}

// createsDuring 은 fn 이 도는 동안 러너가 만든 컨테이너(이미지가 runner-python:test 이거나 러너의 표지가 붙은 것)의 수를
// Docker 의 이벤트로 센다 — 잠깐 만들고 지운 것도 센다.
func createsDuring(t *testing.T, fn func()) int {
	t.Helper()
	since := time.Now().Add(-50 * time.Millisecond)
	fn()
	time.Sleep(300 * time.Millisecond)
	until := time.Now()
	out, err := dockerOut("events", "--since", dockerTime(since), "--until", dockerTime(until),
		"--filter", "type=container", "--filter", "event=create", "--format", "{{json .Actor.Attributes}}")
	if err != nil {
		t.Fatalf("docker events: %v %s", err, out)
	}
	n := 0
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		var attrs map[string]string
		if json.Unmarshal(sc.Bytes(), &attrs) != nil {
			continue
		}
		if attrs["image"] == testImage || attrs[labelOwner] == ownerValue {
			n++
		}
	}
	return n
}

func expectNoContainer(t *testing.T, fn func()) {
	t.Helper()
	if n := createsDuring(t, fn); n != 0 {
		t.Fatalf("컨테이너가 뜨지 않아야 하는데 %d개가 만들어졌다", n)
	}
}

// waitFor 는 cond 가 참이 되기를 기다린다.
func waitFor(t *testing.T, within time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(within)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("%v 안에 일어나지 않았다: %s", within, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
