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
)

var (
	apiVersion   = regexp.MustCompile(`^/v[0-9]+\.[0-9]+`)
	reArchive    = regexp.MustCompile(`^/containers/[^/]+/archive$`)
	reExecStart  = regexp.MustCompile(`^/exec/[^/]+/start$`)
	reContainer  = regexp.MustCompile(`^/containers/[^/]+$`)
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
		close(e.release)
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
	default:
		return faultNone
	}
	e.mu.Lock()
	e.hits[f]++
	e.mu.Unlock()
	return f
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
