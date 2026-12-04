// Package engine 은 Docker 엔진 API 를 유닉스 소켓 위의 HTTP 로 직접 부른다(표준 라이브러리만).
// 러너가 쓰는 길만 둔다: 정보 · 이미지 조회 · 볼륨과 컨테이너의 만들기/시작/조회/죽이기/지우기 · 파일 넣기/꺼내기 · exec.
// 어느 길도 이미지를 받아 오지 않는다(명세 §14 "러너는 실행 때 이미지를 받지 않는다").
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// responseByteLimit 는 JSON 응답 하나를 해석할 상한.
const responseByteLimit = 8 << 20

// ErrNotFound 는 엔진이 404 로 답한 것(그 컨테이너 · 이미지 · 파일이 없다).
var ErrNotFound = errors.New("docker: not found")

// Client 는 엔진 하나에 잇는 클라이언트.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// New 는 socketPath 의 유닉스 소켓으로 잇는다.
func New(socketPath string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var dialer net.Dialer
			return dialer.DialContext(ctx, "unix", socketPath)
		},
		MaxIdleConns: 4,
	}
	return &Client{baseURL: "http://docker", httpClient: &http.Client{Transport: transport}}
}

// EngineError 는 엔진이 2xx 가 아닌 상태로 답한 것. Message 는 엔진의 글(제출의 내용은 들어 있지 않다).
type EngineError struct {
	Method, Path string
	StatusCode   int
	Message      string
}

func (engineError *EngineError) Error() string {
	return fmt.Sprintf("docker %s %s: %d %s", engineError.Method, engineError.Path, engineError.StatusCode, engineError.Message)
}

func (engineError *EngineError) Unwrap() error {
	if engineError.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	return nil
}

func (client *Client) send(ctx context.Context, method, path string, contentType string, body io.Reader) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, method, client.baseURL+path, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	response, err := client.httpClient.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		defer response.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		var message struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &message) != nil || message.Message == "" {
			message.Message = strings.TrimSpace(string(raw))
		}
		return nil, &EngineError{Method: method, Path: strings.SplitN(path, "?", 2)[0], StatusCode: response.StatusCode, Message: message.Message}
	}
	return response, nil
}

// call 은 JSON 을 보내고(body 가 nil 이면 없이) JSON 을 받는다(target 이 nil 이면 버린다).
func (client *Client) call(ctx context.Context, method, path string, body any, target any) error {
	var reader io.Reader
	contentType := ""
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader, contentType = bytes.NewReader(encoded), "application/json"
	}
	response, err := client.send(ctx, method, path, contentType, reader)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if target == nil {
		_, err = io.Copy(io.Discard, io.LimitReader(response.Body, responseByteLimit))
		return err
	}
	return json.NewDecoder(io.LimitReader(response.Body, responseByteLimit)).Decode(target)
}

// DefaultRuntime 은 엔진의 기본 컨테이너 런타임(GET /info).
func (client *Client) DefaultRuntime(ctx context.Context) (string, error) {
	var info struct {
		DefaultRuntime string `json:"DefaultRuntime"`
	}
	if err := client.call(ctx, http.MethodGet, "/info", nil, &info); err != nil {
		return "", err
	}
	return info.DefaultRuntime, nil
}

// ImagePresent 는 이미지가 이 엔진에 있는가(받아 오지 않는다).
func (client *Client) ImagePresent(ctx context.Context, image string) (bool, error) {
	err := client.call(ctx, http.MethodGet, "/images/"+url.PathEscape(image)+"/json", nil, nil)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// CreateVolume 은 이름 · 드라이버 옵션 · 표지로 볼륨을 만든다.
func (client *Client) CreateVolume(ctx context.Context, name string, driverOptions, labels map[string]string) error {
	body := map[string]any{"Name": name, "Driver": "local", "DriverOpts": driverOptions, "Labels": labels}
	return client.call(ctx, http.MethodPost, "/volumes/create", body, nil)
}

// RemoveVolume 은 볼륨을 지운다. 이미 없으면 nil.
func (client *Client) RemoveVolume(ctx context.Context, name string) error {
	err := client.call(ctx, http.MethodDelete, "/volumes/"+url.PathEscape(name), nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// LabeledVolume 은 표지로 고른 볼륨 하나.
type LabeledVolume struct {
	Name   string            `json:"Name"`
	Labels map[string]string `json:"Labels"`
}

// ListVolumes 는 표지 label(`key=value`)이 붙은 볼륨.
func (client *Client) ListVolumes(ctx context.Context, label string) ([]LabeledVolume, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {label}})
	var listed struct {
		Volumes []LabeledVolume `json:"Volumes"`
	}
	err := client.call(ctx, http.MethodGet, "/volumes?filters="+url.QueryEscape(string(filters)), nil, &listed)
	return listed.Volumes, err
}

// CreateContainer 는 이름 name 으로 컨테이너를 만든다(시작하지 않는다). 설정은 부르는 쪽이 코드로 고정한 것이다.
func (client *Client) CreateContainer(ctx context.Context, name string, configuration any) (string, error) {
	var created struct {
		ID string `json:"Id"`
	}
	if err := client.call(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), configuration, &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", errors.New("docker create: 빈 ID")
	}
	return created.ID, nil
}

// StartContainer 는 만든 컨테이너를 시작한다.
func (client *Client) StartContainer(ctx context.Context, id string) error {
	return client.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/start", nil, nil)
}

// KillContainer 는 SIGKILL 을 보낸다. 이미 멈췄으면(409) 오류가 아니다.
func (client *Client) KillContainer(ctx context.Context, id string) error {
	err := client.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/kill?signal=KILL", nil, nil)
	var engineError *EngineError
	if errors.As(err, &engineError) && engineError.StatusCode == http.StatusConflict {
		return nil
	}
	return err
}

// RemoveContainer 는 컨테이너를 강제로 지운다(익명 볼륨과 함께). 이미 없으면 nil.
func (client *Client) RemoveContainer(ctx context.Context, id string) error {
	err := client.call(ctx, http.MethodDelete, "/containers/"+url.PathEscape(id)+"?force=1&v=1", nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// ContainerState 는 GET /containers/{id}/json 에서 쓰는 칸.
type ContainerState struct {
	Running   bool `json:"Running"`
	OOMKilled bool `json:"OOMKilled"`
	ExitCode  int  `json:"ExitCode"`
}

// InspectContainer 는 컨테이너의 상태.
func (client *Client) InspectContainer(ctx context.Context, id string) (ContainerState, error) {
	var inspected struct {
		State ContainerState `json:"State"`
	}
	err := client.call(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &inspected)
	return inspected.State, err
}

// LabeledContainer 는 표지로 고른 컨테이너 하나(멈춘 것 포함).
type LabeledContainer struct {
	ID     string            `json:"Id"`
	Names  []string          `json:"Names"`
	Labels map[string]string `json:"Labels"`
}

// ListContainers 는 표지 label(`key=value`)이 붙은 컨테이너(멈춘 것 포함).
func (client *Client) ListContainers(ctx context.Context, label string) ([]LabeledContainer, error) {
	filters, _ := json.Marshal(map[string][]string{"label": {label}})
	var containers []LabeledContainer
	err := client.call(ctx, http.MethodGet, "/containers/json?all=1&filters="+url.QueryEscape(string(filters)), nil, &containers)
	return containers, err
}

// PutArchive 는 tar 를 컨테이너의 directory 아래에 푼다(tar 의 uid/gid/mode 를 그대로 쓴다).
func (client *Client) PutArchive(ctx context.Context, id, directory string, archive []byte) error {
	path := "/containers/" + url.PathEscape(id) + "/archive?noOverwriteDirNonDir=1&path=" + url.QueryEscape(directory)
	response, err := client.send(ctx, http.MethodPut, path, "application/x-tar", bytes.NewReader(archive))
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, err = io.Copy(io.Discard, io.LimitReader(response.Body, responseByteLimit))
	return err
}

// GetArchive 는 컨테이너의 path 하나를 tar 로 꺼낸다(링크는 따라가지 않는다). 없으면 ErrNotFound.
// 돌려준 몸은 부르는 쪽이 닫는다.
func (client *Client) GetArchive(ctx context.Context, id, path string) (io.ReadCloser, error) {
	response, err := client.send(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/archive?path="+url.QueryEscape(path), "", nil)
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

// ExecOptions 는 컨테이너 안에서 돌릴 고정 명령.
type ExecOptions struct {
	Command     []string
	User        string
	WorkingDir  string
	Environment []string
}

// CreateExec 는 명령을 만든다(아직 시작하지 않는다).
func (client *Client) CreateExec(ctx context.Context, id string, options ExecOptions) (string, error) {
	body := map[string]any{
		"AttachStdin": false, "AttachStdout": true, "AttachStderr": true, "Tty": false,
		"Cmd": options.Command, "User": options.User, "WorkingDir": options.WorkingDir, "Env": options.Environment,
		"Privileged": false,
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := client.call(ctx, http.MethodPost, "/containers/"+url.PathEscape(id)+"/exec", body, &created); err != nil {
		return "", err
	}
	if created.ID == "" {
		return "", errors.New("docker exec: 빈 ID")
	}
	return created.ID, nil
}

// StartExec 는 명령을 시작하고 출력의 스트림(stdout · stderr 가 섞인 다중화 꼴)을 돌려준다.
// 명령의 출력이 모두 닫히면 스트림이 끝난다. 돌려준 몸은 부르는 쪽이 닫는다.
func (client *Client) StartExec(ctx context.Context, execID string) (io.ReadCloser, error) {
	body, _ := json.Marshal(map[string]any{"Detach": false, "Tty": false})
	response, err := client.send(ctx, http.MethodPost, "/exec/"+url.PathEscape(execID)+"/start", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

// ErrExitCodeMissing 은 엔진이 명령이 끝났다면서 종료 코드를 비워 답한 것 — 종료 코드를 모른다(0 으로 읽지 않는다).
var ErrExitCodeMissing = errors.New("엔진이 끝난 명령의 종료 코드를 비워 답했다")

// ExecExitCode 는 끝난 명령의 종료 코드(아직 돌면 running = true). 끝났는데 종료 코드가 비었으면 ErrExitCodeMissing.
func (client *Client) ExecExitCode(ctx context.Context, execID string) (exitCode int, running bool, err error) {
	var inspected struct {
		Running  bool `json:"Running"`
		ExitCode *int `json:"ExitCode"`
	}
	if err := client.call(ctx, http.MethodGet, "/exec/"+url.PathEscape(execID)+"/json", nil, &inspected); err != nil {
		return 0, false, err
	}
	if inspected.ExitCode == nil {
		if inspected.Running {
			return 0, true, nil
		}
		return 0, false, ErrExitCodeMissing
	}
	return *inspected.ExitCode, inspected.Running, nil
}
