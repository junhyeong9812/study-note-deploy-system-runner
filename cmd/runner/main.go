// runner 는 제출한 코드를 격리 컨테이너에서 준비된 테스트로 돌리는 서비스다(README.md).
package main

import (
	"context"
	"errors"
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
	counter, err := usage.Open(settings.StateDirectory, settings.DailyLimit, time.Now)
	if err != nil {
		return err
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

	rootContext, cancelRoot := context.WithCancel(context.Background())
	defer cancelRoot()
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
	// 도는 실행의 맥락을 끊는다 — 실행은 컨테이너를 지운 뒤 끝난다.
	cancelRoot()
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
