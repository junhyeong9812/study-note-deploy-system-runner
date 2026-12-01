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
	"runner/internal/usage"
)

func main() {
	logger := log.New(os.Stderr, "", log.LstdFlags|log.Lmicroseconds)
	if err := run(logger); err != nil {
		logger.Printf("ERROR 러너를 띄우지 못했다: %v", err)
		os.Exit(1)
	}
}

func run(logger *log.Logger) error {
	settings, err := configuration.Load(os.Getenv)
	if err != nil {
		return err
	}
	// 상태 폴더에 쓸 수 없거나 다른 러너가 잠가 두었으면 뜨지 않는다(명세 §16 — 러너는 하나만 돈다).
	counter, err := usage.Open(settings.StateDirectory, settings.DailyLimit, time.Now)
	if err != nil {
		return fmt.Errorf("RUNNER_STATE_DIR=%s: %w", settings.StateDirectory, err)
	}
	client := engine.New(settings.DockerSocket)
	cleaner := &execution.Cleaner{Engine: client, Logger: logger, Now: time.Now}
	server := &httpapi.Server{
		RunSecret:      settings.RunSecret,
		SettingsSecret: settings.SettingsSecret,
		Runtime:        runtimeName(client, settings.ContainerRuntime, logger),
		Executor:       &execution.Executor{Engine: client, Image: settings.ImagePython, Runtime: settings.ContainerRuntime, Cleaner: cleaner, Now: time.Now},
		Cleaner:        cleaner,
		Usage:          counter,
		Logger:         logger,
	}

	// 요청 맥락의 뿌리 — 내릴 때 까닭 ErrShuttingDown 으로 끊어, 도는 실행이 클라이언트의 끊음과 갈라 503 으로 답하게 한다.
	rootContext, cancelRoot := context.WithCancelCause(context.Background())
	defer cancelRoot(execution.ErrShuttingDown)
	go cleaner.SweepEvery(rootContext, execution.SweepInterval)

	httpServer := &http.Server{
		Addr:              settings.Address,
		Handler:           server.Handler(os.Stdout),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       time.Minute,
		BaseContext:       func(_ net.Listener) context.Context { return rootContext },
	}
	served := make(chan error, 1)
	go func() { served <- httpServer.ListenAndServe() }()
	logger.Printf("INFO 러너가 뜬다 addr=%s image=%s runtime=%q daily_limit=%d", settings.Address, settings.ImagePython, settings.ContainerRuntime, settings.DailyLimit)

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT)
	select {
	case err := <-served:
		return err
	case received := <-signals:
		logger.Printf("INFO %v — 도는 실행을 멈추고(컨테이너를 지우고) 내린다", received)
	}
	// 도는 실행의 맥락을 끊는다 — 실행은 컨테이너를 지운 뒤 503 runner_error(shutting_down)로 답하고 끝난다.
	cancelRoot(execution.ErrShuttingDown)
	shutdownContext, cancelShutdown := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShutdown()
	if err := httpServer.Shutdown(shutdownContext); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// runtimeName 은 응답 · 헬스에 싣는 런타임의 이름: 설정한 것, 비면 엔진의 기본(한 번 읽으면 둔다).
func runtimeName(client *engine.Client, configured string, logger *log.Logger) func(ctx context.Context) string {
	if configured != "" {
		return func(context.Context) string { return configured }
	}
	var mutex sync.Mutex
	known := ""
	return func(ctx context.Context) string {
		mutex.Lock()
		defer mutex.Unlock()
		if known != "" {
			return known
		}
		name, err := client.DefaultRuntime(ctx)
		if err != nil {
			logger.Printf("WARN 엔진의 기본 런타임을 읽지 못했다: %v", err)
			return ""
		}
		known = name
		return known
	}
}
