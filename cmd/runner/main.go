// runner 는 제출한 코드를 격리 컨테이너에서 준비된 테스트로 돌리는 서비스다(README.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"runner/internal/configuration"
	"runner/internal/engine"
	"runner/internal/execution"
	"runner/internal/httpapi"
	"runner/internal/logstream"
	"runner/internal/usage"
)

// shutdownTimeout 은 SIGTERM 뒤 도는 실행의 뒷정리를 기다리는 기한 — 뒷정리의 가장 긴 시간(execution.LongestWindDown · 79초)에
// 응답을 쓰는 여유를 더한 것. 그 뒤 main 이 로그 줄을 보내기를 logFlushTimeout 까지 더 기다리므로(84초 + 1초 = 85초),
// compose 의 stop_grace_period(90s)는 그 합보다 길어야 한다(main_test.go 가 본다).
const shutdownTimeout = execution.LongestWindDown + 5*time.Second

// runtimeLookupTimeout 은 엔진에 기본 런타임의 이름을 묻는 한 번의 기한(명세 §17 — /info 가 붙잡혀도 헬스가 5초쯤 안에 답한다).
const runtimeLookupTimeout = 2 * time.Second

// logFlushTimeout 은 끝나기 전에 아직 보내지 못한 로그 줄을 Redis 로 보내기를 기다리는 기한
// (보내기 한 번은 연결 0.3초 + 쓰기와 응답 읽기 합쳐 0.3초까지).
const logFlushTimeout = time.Second

func main() {
	// 모든 로그 줄(logger 하나를 cleaner · httpapi · usage 가 함께 쓴다)은 표준 오류에 그대로 남고, LOG_REDIS_URL 이 있으면 Redis Stream 에도 들어간다.
	logOutput := logstream.New(os.Stderr, os.Getenv)
	logger := log.New(logOutput, "", log.LstdFlags|log.Lmicroseconds)
	err := run(logger, logOutput)
	if err != nil {
		logger.Printf("ERROR 러너를 띄우지 못했다: %v", err)
	}
	logOutput.Flush(logFlushTimeout)
	if err != nil {
		os.Exit(1)
	}
}

func run(logger *log.Logger, logOutput *logstream.Writer) error {
	settings, err := configuration.Load(os.Getenv)
	if err != nil {
		return err
	}
	// 상태 폴더에 쓸 수 없거나 다른 러너가 잠가 두었으면 뜨지 않는다(명세 §16 — 러너는 하나만 돈다).
	counter, err := usage.Open(settings.StateDirectory, settings.DailyLimit, time.Now, logger)
	if err != nil {
		return fmt.Errorf("RUNNER_STATE_DIR=%s: %w", settings.StateDirectory, err)
	}
	client := engine.New(settings.DockerSocket)
	cleaner := &execution.Cleaner{Engine: client, Logger: logger, Now: time.Now}
	server := &httpapi.Server{
		RunSecret:      settings.RunSecret,
		SettingsSecret: settings.SettingsSecret,
		Runtime:        runtimeName(client, settings.ContainerRuntime, logger),
		Executor:       &execution.Executor{Engine: client, Images: settings.Images(), Runtime: settings.ContainerRuntime, Cleaner: cleaner, Now: time.Now},
		Cleaner:        cleaner,
		Usage:          counter,
		Logger:         logger,
	}

	// 요청 맥락의 뿌리 — 내릴 때 까닭 ErrShuttingDown 으로 끊어, 도는 실행이 클라이언트의 끊음과 갈라 503 으로 답하게 한다.
	rootContext, cancelRoot := context.WithCancelCause(context.Background())
	defer cancelRoot(execution.ErrShuttingDown)
	go cleaner.SweepEvery(rootContext, execution.SweepInterval)

	httpServer := newHTTPServer(settings.Address, server.Handler(os.Stdout), rootContext, logOutput)
	served := make(chan error, 1)
	go func() { served <- httpServer.ListenAndServe() }()
	logger.Printf("INFO 러너가 뜬다 addr=%s images=%v runtime=%q daily_limit=%d", settings.Address, settings.Images(), settings.ContainerRuntime, settings.DailyLimit)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	select {
	case err := <-served:
		return err
	case received := <-signals:
		logger.Printf("INFO %v — 도는 실행을 멈추고(컨테이너를 지우고) 내린다", received)
	}
	// 도는 실행의 맥락을 끊는다 — 실행은 컨테이너를 지운 뒤 503 runner_error(shutting_down)로 답하고 끝난다.
	// Shutdown 은 그 처리가 끝나기(지우기가 끝나기)를 shutdownTimeout 까지 기다린다(명세 §17).
	cancelRoot(execution.ErrShuttingDown)
	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancelShutdown()
	if err := httpServer.Shutdown(shutdownContext); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// newHTTPServer 는 러너의 HTTP 서버. net/http 가 스스로 남기는 줄(`http: panic serving …` · Accept 오류)도 같은 로그 출력을 지나
// 스트림에 간다 — 그 줄에는 수준 낱말이 없어 error 로 보낸다(처리기의 패닉 · 연결을 받지 못함 — 모두 고장이다).
// 출력의 꼴은 ErrorLog 가 없을 때 net/http 가 쓰던 표준 logger 와 같게 LstdFlags 로 둔다(마이크로초 없음).
func newHTTPServer(address string, handler http.Handler, rootContext context.Context, logOutput *logstream.Writer) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		BaseContext:       func(_ net.Listener) context.Context { return rootContext },
		ErrorLog:          log.New(logOutput.LevelForUnleveled("error"), "", log.LstdFlags),
	}
}

// runtimeName 은 응답 · 헬스에 싣는 런타임의 이름: 설정한 것, 비면 엔진의 기본(한 번 읽으면 둔다).
// 묻는 동안 잠금을 쥐지 않는다 — 엔진의 /info 가 붙잡혀도 한 호출이 다른 호출(헬스)을 기다리게 하지 않는다(명세 §17).
// 묻기마다 runtimeLookupTimeout 의 기한이 있고, 못 읽으면 빈 이름(다음 호출이 다시 묻는다).
func runtimeName(client *engine.Client, configured string, logger *log.Logger) func(ctx context.Context) string {
	if configured != "" {
		return func(context.Context) string { return configured }
	}
	var mutex sync.Mutex
	known := ""
	return func(ctx context.Context) string {
		mutex.Lock()
		name := known
		mutex.Unlock()
		if name != "" {
			return name
		}
		lookupContext, cancel := context.WithTimeout(ctx, runtimeLookupTimeout)
		defer cancel()
		name, err := client.DefaultRuntime(lookupContext)
		if err != nil {
			logger.Printf("WARN 엔진의 기본 런타임을 읽지 못했다: %v", err)
			return ""
		}
		mutex.Lock()
		known = name
		mutex.Unlock()
		return name
	}
}
