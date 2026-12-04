package blackbox_test

// 고장을 끼워 넣는 가짜 엔진(명세 §16 "엔진이 탈 났을 때 … 고장을 끼워 넣는 가짜 엔진으로 테스트를 먼저 쓴다").
// 유닉스 소켓으로 듣고, 요청을 진짜 Docker 소켓으로 그대로 넘긴다. 정한 요청에만 고장을 끼운다.
// exec 의 시작 · attach 처럼 연결을 가로채는(hijack — 101 이나 길이 없는 200) 응답은 날것 그대로 양쪽으로 흘린다.
// 표준 라이브러리만 쓴다.

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// 고장의 이름.
const (
	faultNone        = ""
	faultVolumeDrop  = "volume-drop"  // POST /volumes/create 를 엔진에 넘긴 뒤 응답을 주지 않고 연결을 닫는다
	faultArchiveHold = "archive-hold" // GET /containers/{id}/archive 를 부른 쪽이 끊을 때까지(최대 90초) 붙잡는다
	faultExecCut     = "exec-cut"     // exec 의 출력 스트림을 틀(8바이트 머리 + 몸)의 몸 중간에서 끊는다
	faultDelete500   = "delete-500"   // DELETE /containers/{id} 에 늘 500 으로 답한다(엔진에 넘기지 않는다)

	// §17 로 더한 것.
	faultImageHold  = "image-hold"  // 첫 GET /images/{name}/json 하나를 엔진에 넘기지 않고, 부른 쪽이 끊을 때까지(최대 90초) 붙잡는다
	faultInfoHold   = "info-hold"   // GET /info 를 모두 같은 꼴로 붙잡는다(켠 동안)
	faultDeleteSlow = "delete-slow" // DELETE /containers/{id} 마다 deleteDelay 만큼 늦춘 뒤 넘긴다(그 사이에 부른 쪽이 끊으면 넘기지 않는다)

	// §18 로 더한 것.
	faultCreateLate = "create-late" // POST /containers/create 를 createDelay 만큼 늦춘 뒤, 부른 쪽이 끊었어도 엔진에 넘긴다

	// §28 · 리뷰 1차의 반영(종료 코드를 모를 때)으로 더한 것.
	faultExecInspect500     = "exec-inspect-500"     // GET /exec/{id}/json(명령의 종료 코드 조회)에 엔진에 넘기지 않고 500 · 까닭 execInspectFailure
	faultExecInspectRunning = "exec-inspect-running" // GET /exec/{id}/json 에 엔진에 넘기지 않고 "아직 돈다"(Running true · ExitCode null)

	// 리뷰 2차의 반영으로 더한 것.
	faultExecInspectNull   = "exec-inspect-null"   // GET /exec/{id}/json 에 엔진에 넘기지 않고 "끝났는데 종료 코드가 비었다"(Running false · ExitCode null)
	faultExecInspectForged = "exec-inspect-forged" // GET /exec/{id}/json 에 엔진에 넘기지 않고 500 · 까닭 execInspectForgedFailure(줄바꿈 뒤에 지어낸 로그 줄)
)

// execInspectForgedFailure 는 exec-inspect-forged 의 까닭 — 줄바꿈 뒤에 러너의 실행 줄처럼 보이는 글을 둔다.
const execInspectForgedFailure = "first line\nINFO forged:runner:실행 status=passed"

// execInspectFailure 는 exec-inspect-500 이 엔진의 까닭으로 싣는 글(러너의 로그에 드러나는지 본다).
const execInspectFailure = "blackbox injected exec inspect failure"

// deleteDelay 는 delete-slow 가 지우기 하나를 늦추는 시간.
const deleteDelay = 2 * time.Second

// createDelay 는 create-late 가 컨테이너 만들기를 늦추는 시간(러너의 자체 기한 15초보다 길게 — README "준비 단계의 끊김").
const createDelay = 20 * time.Second

var (
	apiVersion   = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)
	reArchive    = regexp.MustCompile(`^/containers/[^/]+/archive$`)
	reExecStart  = regexp.MustCompile(`^/exec/[^/]+/start$`)
	reContainer  = regexp.MustCompile(`^/containers/[^/]+$`)
	reImageJSON  = regexp.MustCompile(`^/images/.+/json$`)
	reExecJSON   = regexp.MustCompile(`^/exec/[^/]+/json$`)
	reHijackPath = regexp.MustCompile(`^/(exec/[^/]+/start|containers/[^/]+/attach)$`)
)

type faultEngine struct {
	sock     string
	upstream string
	ln       net.Listener

	mu      sync.Mutex
	fault   string
	hits    map[string]int // 고장이 실제로 끼워진 수
	log     []string       // "METHOD 경로 → 코드" (실패 메시지에 싣는다)
	volumes []string       // 엔진이 만들었다고 답한 볼륨의 이름(응답을 버린 것 포함)
	release chan struct{}
	relOnce sync.Once
}

// unhold 는 붙잡고 있는 요청을 모두 놓는다(여러 번 불러도 된다).
func (e *faultEngine) unhold() { e.relOnce.Do(func() { close(e.release) }) }

// logLen 은 지금까지 본 요청의 줄 수(끊은 그때 러너가 어디까지 갔는지 적는 데 쓴다).
func (e *faultEngine) logLen() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.log)
}

// lastCall 은 마지막으로 본 요청의 줄.
func (e *faultEngine) lastCall() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := len(e.log) - 1; i >= 0; i-- {
		if !strings.HasPrefix(e.log[i], "  ") {
			return e.log[i]
		}
	}
	return "(없음)"
}

// upstreamSocket 은 진짜 Docker 소켓(BLACKBOX_DOCKER_SOCKET · 없으면 기본).
func upstreamSocket() string {
	if dockerSocket != "" {
		return dockerSocket
	}
	return "/var/run/docker.sock"
}

// newFaultEngine 은 가짜 엔진을 띄운다(테스트가 끝나면 닫는다). 소켓 경로는 108바이트 한도 때문에 짧은 임시 폴더에 둔다.
func newFaultEngine(t *testing.T, fault string) *faultEngine {
	t.Helper()
	d, err := os.MkdirTemp("", "rbb-")
	if err != nil {
		t.Fatal(err)
	}
	e := &faultEngine{sock: filepath.Join(d, "e.sock"), upstream: upstreamSocket(), fault: fault, hits: map[string]int{}, release: make(chan struct{})}
	if _, err := os.Stat(e.upstream); err != nil {
		t.Fatalf("진짜 Docker 소켓 %s 이 없다: %v", e.upstream, err)
	}
	e.ln, err = net.Listen("unix", e.sock)
	if err != nil {
		t.Fatal(err)
	}
	go e.serve()
	t.Cleanup(func() {
		e.unhold()
		e.ln.Close()
		os.RemoveAll(d)
	})
	return e
}

func (e *faultEngine) setFault(f string) {
	e.mu.Lock()
	e.fault = f
	e.mu.Unlock()
}

func (e *faultEngine) hit(f string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hits[f]
}

func (e *faultEngine) record(s string) {
	e.mu.Lock()
	e.log = append(e.log, s)
	e.mu.Unlock()
}

func (e *faultEngine) String() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return "가짜 엔진이 본 요청:\n  " + strings.Join(e.log, "\n  ")
}

func (e *faultEngine) createdVolumes() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string{}, e.volumes...)
}

// active 는 이 요청에 끼울 고장(없으면 "").
func (e *faultEngine) active(method, path string) string {
	e.mu.Lock()
	f := e.fault
	e.mu.Unlock()
	switch {
	case f == faultVolumeDrop && method == "POST" && path == "/volumes/create":
	case f == faultArchiveHold && method == "GET" && reArchive.MatchString(path):
	case f == faultExecCut && method == "POST" && reExecStart.MatchString(path):
	case f == faultDelete500 && method == "DELETE" && reContainer.MatchString(path):
	case f == faultDeleteSlow && method == "DELETE" && reContainer.MatchString(path):
	case f == faultInfoHold && method == "GET" && path == "/info":
	case f == faultCreateLate && method == "POST" && path == "/containers/create":
	case (f == faultExecInspect500 || f == faultExecInspectRunning || f == faultExecInspectNull || f == faultExecInspectForged) && method == "GET" && reExecJSON.MatchString(path):
	case f == faultImageHold && method == "GET" && reImageJSON.MatchString(path):
		e.mu.Lock()
		first := e.hits[f] == 0 // 첫 하나만 붙잡는다(뒤의 /health 등은 그대로 넘긴다)
		if first {
			e.hits[f]++
		}
		e.mu.Unlock()
		if !first {
			return faultNone
		}
		return f
	default:
		return faultNone
	}
	e.mu.Lock()
	e.hits[f]++
	e.mu.Unlock()
	return f
}

// clientGone 은 부른 쪽이 연결을 끊으면 닫히는 채널(다음 요청이 오면 닫히지 않는다 — Peek 은 읽은 것을 남긴다).
// 이것을 부른 뒤에는 cbr 을 다시 읽지 않는다(연결을 닫고 끝낸다).
func clientGone(cbr *bufio.Reader) <-chan struct{} {
	gone := make(chan struct{})
	go func() {
		if _, err := cbr.Peek(1); err != nil {
			close(gone)
		}
	}()
	return gone
}

func (e *faultEngine) serve() {
	for {
		c, err := e.ln.Accept()
		if err != nil {
			return
		}
		go e.handle(c)
	}
}

func (e *faultEngine) handle(c net.Conn) {
	defer c.Close()
	up, err := net.Dial("unix", e.upstream)
	if err != nil {
		e.record("진짜 엔진에 닿지 못했다: " + err.Error())
		return
	}
	defer up.Close()
	cbr, ubr := bufio.NewReader(c), bufio.NewReader(up)
	for {
		req, err := http.ReadRequest(cbr)
		if err != nil {
			return
		}
		path := apiVersion.ReplaceAllString(req.URL.Path, "")
		fault := e.active(req.Method, path)

		if fault == faultDelete500 {
			_, _ = io.Copy(io.Discard, req.Body)
			msg := `{"message":"blackbox: injected delete failure"}`
			fmt.Fprintf(c, "HTTP/1.1 500 Internal Server Error\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", len(msg), msg)
			e.record(fmt.Sprintf("%s %s → 500 (고장)", req.Method, path))
			continue
		}
		if fault == faultExecInspect500 || fault == faultExecInspectRunning || fault == faultExecInspectNull || fault == faultExecInspectForged {
			_, _ = io.Copy(io.Discard, req.Body)
			status, msg := "500 Internal Server Error", `{"message":"`+execInspectFailure+`"}`
			switch fault {
			case faultExecInspectRunning:
				status, msg = "200 OK", `{"Running":true,"ExitCode":null}`
			case faultExecInspectNull:
				status, msg = "200 OK", `{"Running":false,"ExitCode":null}`
			case faultExecInspectForged:
				encoded, _ := json.Marshal(map[string]string{"message": execInspectForgedFailure})
				msg = string(encoded)
			}
			fmt.Fprintf(c, "HTTP/1.1 %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\n\r\n%s", status, len(msg), msg)
			e.record(fmt.Sprintf("%s %s → %s (고장)", req.Method, path, status))
			continue
		}
		if fault == faultImageHold || fault == faultInfoHold {
			_, _ = io.Copy(io.Discard, req.Body)
			e.record(fmt.Sprintf("%s %s → 붙잡음(고장 — 엔진에 넘기지 않는다)", req.Method, path))
			select {
			case <-clientGone(cbr):
				e.record("  ↳ 부른 쪽이 끊음")
			case <-e.release:
			case <-time.After(90 * time.Second):
			}
			return
		}
		if fault == faultDeleteSlow {
			_, _ = io.Copy(io.Discard, req.Body)
			select {
			case <-clientGone(cbr):
				e.record(fmt.Sprintf("%s %s → 늦추는 사이에 부른 쪽이 끊음 — 넘기지 않음(고장)", req.Method, path))
				return
			case <-e.release:
				return
			case <-time.After(deleteDelay):
			}
			req.Body = http.NoBody
			req.Close = true
			if err := req.Write(up); err != nil {
				return
			}
			resp, err := http.ReadResponse(ubr, req)
			if err != nil {
				return
			}
			e.mu.Lock()
			e.hits["delete-slow-forwarded"]++
			e.mu.Unlock()
			e.record(fmt.Sprintf("%s %s → %d (%v 늦춤)", req.Method, path, resp.StatusCode, deleteDelay))
			resp.Close = true
			_ = resp.Write(c)
			return
		}
		if fault == faultCreateLate {
			body, _ := io.ReadAll(req.Body)
			gone := clientGone(cbr)
			select {
			case <-e.release:
				return
			case <-time.After(createDelay):
			}
			cut := ""
			select {
			case <-gone:
				cut = " · 부른 쪽은 이미 끊음"
			default:
			}
			req.Body = io.NopCloser(bytes.NewReader(body))
			req.ContentLength = int64(len(body))
			req.Close = true
			if err := req.Write(up); err != nil {
				return
			}
			resp, err := http.ReadResponse(ubr, req)
			if err != nil {
				return
			}
			e.mu.Lock()
			e.hits["create-late-forwarded"]++
			if resp.StatusCode == http.StatusCreated {
				e.hits["create-late-created"]++
			}
			e.mu.Unlock()
			e.record(fmt.Sprintf("%s %s?%s → %d (%v 늦춰 넘김%s — 고장)", req.Method, path, req.URL.RawQuery, resp.StatusCode, createDelay, cut))
			resp.Close = true
			_ = resp.Write(c)
			return
		}
		if err := req.Write(up); err != nil {
			return
		}
		resp, err := http.ReadResponse(ubr, req)
		if err != nil {
			return
		}
		e.record(fmt.Sprintf("%s %s → %d", req.Method, path, resp.StatusCode))

		if req.Method == "POST" && path == "/volumes/create" {
			b, _ := io.ReadAll(resp.Body)
			var v struct{ Name string }
			if json.Unmarshal(b, &v) == nil && v.Name != "" {
				e.mu.Lock()
				e.volumes = append(e.volumes, v.Name)
				e.mu.Unlock()
			}
			if fault == faultVolumeDrop {
				e.record("  ↳ 응답을 버리고 연결을 닫음(고장)")
				return
			}
			resp.Body = io.NopCloser(bytes.NewReader(b))
		}
		if fault == faultArchiveHold {
			e.record("  ↳ 응답을 붙잡음(고장)")
			gone := make(chan struct{})
			go func() { _, _ = io.Copy(io.Discard, cbr); close(gone) }()
			select {
			case <-gone:
			case <-e.release:
			case <-time.After(90 * time.Second):
			}
			return
		}

		hijacked := resp.StatusCode == http.StatusSwitchingProtocols ||
			(resp.StatusCode == 200 && resp.ContentLength < 0 && len(resp.TransferEncoding) == 0 && reHijackPath.MatchString(path))
		if hijacked {
			fmt.Fprintf(c, "HTTP/%d.%d %s\r\n", resp.ProtoMajor, resp.ProtoMinor, resp.Status)
			_ = resp.Header.Write(c)
			_, _ = io.WriteString(c, "\r\n")
			go func() {
				_, _ = io.Copy(up, cbr)
				if uc, ok := up.(*net.UnixConn); ok {
					_ = uc.CloseWrite()
				}
			}()
			if fault == faultExecCut {
				e.cutFrames(c, ubr)
			} else {
				_, _ = io.Copy(c, ubr)
			}
			return
		}
		if err := resp.Write(c); err != nil {
			return
		}
		if resp.Close || req.Close {
			return
		}
	}
}

// cutFrames 는 다중화 스트림(8바이트 머리 + 몸)을 넘기다, 몸이 2바이트 이상인 첫 틀의 몸 절반만 보내고 끊는다.
func (e *faultEngine) cutFrames(c net.Conn, src io.Reader) {
	hdr := make([]byte, 8)
	for {
		if _, err := io.ReadFull(src, hdr); err != nil {
			return
		}
		n := binary.BigEndian.Uint32(hdr[4:])
		body := make([]byte, n)
		if _, err := io.ReadFull(src, body); err != nil {
			return
		}
		if n >= 2 {
			_, _ = c.Write(hdr)
			_, _ = c.Write(body[:n/2])
			e.mu.Lock()
			e.hits["exec-cut-frame"]++
			e.mu.Unlock()
			e.record(fmt.Sprintf("  ↳ 틀(몸 %d바이트)의 %d바이트에서 끊음(고장)", n, n/2))
			return
		}
		_, _ = c.Write(hdr)
		_, _ = c.Write(body)
	}
}
