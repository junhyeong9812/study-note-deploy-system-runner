// Package execution 은 검사를 통과한 제출을 새 컨테이너에서 돌리고 판정한다(명세 §14 "실행" · "끝내기" · §15).
//
// 차례: 볼륨(tmpfs) 만들기 → 컨테이너를 대기 상태로 띄움 → 엔진의 archive API 로 /work 에 파일을 넣음 →
// exec 로 언어의 고정 명령 → 결과 파일(과 빌드 실패의 표식)을 archive API 로 꺼냄 → 판정 → 컨테이너와 볼륨을 지움(어떤 끝에서도).
// tmpfs 마운트(--tmpfs)에는 archive API 로 넣을 수 없어서(실측 — TESTING.md) tmpfs 를 쓰는 볼륨을 쓴다.
// 컨테이너의 설정은 이 파일의 상수 · 언어 설정(internal/language) · 러너의 설정(언어마다의 이미지)에서 온다 —
// 요청의 글은 language 로 그 덩어리를 고를 뿐 이미지 · 명령 · 마운트 · 런타임 · 상한을 고르지 못한다. 격리는 언어와 상관없이 하나이고,
// 작업 자리의 noexec 하나만 언어 설정의 칸(RunsWorkspaceExecutables — Go · Rust)으로 갈린다(workVolumeDriverOptions).
package execution

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"runner/internal/engine"
	"runner/internal/language"
	"runner/internal/submission"
	"runner/internal/verdict"
)

// 러너의 표지(명세 §14 · TESTING.md "컨테이너의 표지 · 이름"). 지우는 것은 이 표지가 붙고 이름이 namePrefix 로 시작하는 것뿐.
const (
	LabelOwner   = "runner.owner"
	OwnerValue   = "study-note-runner"
	LabelCreated = "runner.created"
	namePrefix   = "runner-"
)

// 실행의 상한(명세 §14 "실행" · §15).
const (
	preparationAllowance  = 10 * time.Second // 벽시계 상한 = 실행의 시작부터 time_limit_seconds + 준비 여유 — 빌드 단계도 이 안
	memoryLimitBytes      = 512 << 20        // swap 을 같게 둬 swap 0
	processLimit          = 128
	cpuNanoUnits          = 1_000_000_000                                 // CPU 1.0
	coreLimitBytes        = 1                                             // 0 이 아니라 1 — containerConfiguration 의 Ulimits 주석
	workVolumeBaseOptions = "size=64m,mode=0755,uid=0,gid=0,nosuid,nodev" // noexec 는 workVolumeDriverOptions 가 언어 설정의 칸으로 붙인다
	containerLogMaxSize   = "256k"
	MaxResultFileBytes    = 1 << 20
	engineChangeTimeout   = 15 * time.Second // 엔진의 상태를 바꾸는 호출 하나의 기한(요청의 취소와 무관 — 명세 §17)
)

// ErrShuttingDown 은 러너가 내려가는 중(SIGTERM)이라 실행을 끊은 까닭 — 요청 맥락의 뿌리를 이 까닭으로 끊는다(cmd/runner).
// 클라이언트가 끊은 것(까닭 context.Canceled)과 가르는 것은 interrupted 한 곳뿐이다.
var ErrShuttingDown = errors.New("러너가 내려가는 중이다")

// ReasonShuttingDown 은 러너가 내려가는 중이라 끊긴 실행의 runner_error 까닭(명세 §16).
const ReasonShuttingDown = "shutting_down"

// Result 는 한 실행의 끝.
type Result struct {
	Status          string
	Reason          string
	Detail          string // runner_error 의 까닭(엔진의 글 — 제출의 내용은 없다)
	Tests           []verdict.TestResult
	Output          string
	OutputTruncated bool
	Duration        time.Duration
	ExitCode        int  // 고정 명령의 종료 코드(종료 코드를 보는 언어만 passed 를 낮추는 데 쓴다 — 그 밖은 로그에만). 모르면 -1
	Cancelled       bool // 클라이언트가 요청을 끊어 멈췄다(응답을 받을 쪽이 없다)
	// ExitCodeUnknown 은 종료 코드를 읽지 못한 까닭(엔진의 오류 · 아직 돈다는 답 — 읽었으면 빔). 판정은 ExitCode -1 로 그대로 하고
	// (종료 코드를 보는 언어에서는 낮춘다), httpapi 가 실행 줄과 함께 WARN 한 줄로 남긴다 — 엔진의 문제가 tool_failed 뒤에 묻히지 않게.
	ExitCodeUnknown string
}

// Executor 는 컨테이너 하나로 제출 하나를 돌린다.
type Executor struct {
	Engine  *engine.Client
	Images  map[string]string // 켠 언어 → 이미지(configuration.Images — 여기 없는 언어는 받지 않는다)
	Runtime string            // 비면 엔진의 기본
	Cleaner *Cleaner
	Now     func() time.Time
}

// ImagePresent 는 언어 languageName 의 이미지가 엔진에 있는가.
func (executor *Executor) ImagePresent(ctx context.Context, languageName string) (bool, error) {
	return executor.Engine.ImagePresent(ctx, executor.Images[languageName])
}

func randomSuffix() string {
	bytes := make([]byte, 8)
	_, _ = rand.Read(bytes)
	return hex.EncodeToString(bytes)
}

// Run 은 parsed 를 돌려 판정한다. 컨테이너와 볼륨은 돌려주기 전에 지운다(요청의 취소와 무관한 맥락에서).
func (executor *Executor) Run(requestContext context.Context, parsed *submission.Submission) (result Result) {
	startedAt := executor.Now()
	defer func() { result.Duration = executor.Now().Sub(startedAt) }()
	result.ExitCode = -1
	settings, _ := language.Lookup(parsed.Language) // Parse 가 아는 이름만 받았다

	suffix := randomSuffix()
	containerName := namePrefix + "run-" + suffix
	volumeName := namePrefix + "work-" + suffix
	labels := map[string]string{LabelOwner: OwnerValue, LabelCreated: strconv.FormatInt(startedAt.Unix(), 10)}

	runContext, cancelRun := context.WithDeadline(requestContext, runDeadline(startedAt, parsed.TimeLimitSeconds))
	defer cancelRun()

	// 준비 단계의 뒷정리(명세 §17 — 구조로):
	// ① 엔진의 상태를 바꾸는 호출(볼륨 만들기 · 컨테이너 만들기 · 시작 · 파일 넣기)은 changeEngine(요청의 취소와 무관한 자체 기한)으로
	//    엔진의 답을 끝까지 받는다 — 끊김이 호출을 도중에 끊어 "엔진이 만들었는지 모르는 것"이 생기지 않는다.
	// ② 지울 이름은 만들기를 부르기 전에 쥔다 — 엔진이 만들고 응답만 잃어도(명세 §16) 정해 둔 이름으로 지운다.
	// ③ 끊김(클라이언트 · 내려가는 중 · 기한)은 단계와 단계 사이(stoppedBetween)에서만 보고, 본 뒤에는 돌아가 쥔 것을 전부 지운다.
	// ④ 지우기(아래 defer)는 Run 이 돌아갈 때만 돈다 — 만들기 호출은 이미 돌아와 있다(지우기가 만들기를 앞지르지 않는다).
	requestedContainerName, requestedVolumeName, containerID := "", "", ""
	defer func() {
		executor.Cleaner.RemoveRun(containerID, requestedContainerName, requestedVolumeName)
	}()
	// fail 은 단계의 오류를 끝으로 바꾼다(stopped) — 그때까지 읽은 출력은 싣는다.
	fail := func(step string, err error) Result {
		failed := stopped(runContext, requestContext, step, err)
		failed.Output, failed.OutputTruncated = result.Output, result.OutputTruncated
		return failed
	}
	// stoppedBetween 은 다음 단계(step)로 가기 전에 끊겼는가를 본다.
	stoppedBetween := func(step string) (Result, bool) {
		if runContext.Err() == nil {
			return Result{}, false
		}
		return fail(step, runContext.Err()), true
	}

	if stoppedResult, stop := stoppedBetween("볼륨 만들기"); stop {
		return stoppedResult
	}
	requestedVolumeName = volumeName
	volumeOptions := workVolumeDriverOptions(settings.RunsWorkspaceExecutables)
	if err := changeEngine(func(ctx context.Context) error {
		return executor.Engine.CreateVolume(ctx, volumeName, volumeOptions, labels)
	}); err != nil {
		return fail("볼륨 만들기", err)
	}

	if stoppedResult, stop := stoppedBetween("컨테이너 만들기"); stop {
		return stoppedResult
	}
	requestedContainerName = containerName
	if err := changeEngine(func(ctx context.Context) (err error) {
		containerID, err = executor.Engine.CreateContainer(ctx, containerName, executor.containerConfiguration(volumeName, volumeOptions, labels, executor.Images[parsed.Language], settings.Environment))
		return err
	}); err != nil {
		return fail("컨테이너 만들기", err)
	}

	if stoppedResult, stop := stoppedBetween("컨테이너 시작"); stop {
		return stoppedResult
	}
	if err := changeEngine(func(ctx context.Context) error { return executor.Engine.StartContainer(ctx, containerID) }); err != nil {
		return fail("컨테이너 시작", err)
	}

	archive, err := buildWorkspaceArchive(parsed, startedAt)
	if err != nil {
		return runnerError("작업 폴더의 tar 만들기", err)
	}
	if stoppedResult, stop := stoppedBetween("파일 넣기"); stop {
		return stoppedResult
	}
	if err := changeEngine(func(ctx context.Context) error {
		return executor.Engine.PutArchive(ctx, containerID, workDirectory, archive)
	}); err != nil {
		return fail("파일 넣기", err)
	}

	// 여기부터는 엔진에 새로 만드는 것이 없다(exec 는 컨테이너와 함께 사라진다) — 끊김이 호출을 곧바로 끊어도 된다.
	if stoppedResult, stop := stoppedBetween("명령 만들기"); stop {
		return stoppedResult
	}
	execID, err := executor.Engine.CreateExec(runContext, containerID, engine.ExecOptions{
		Command: settings.Command, User: fmt.Sprintf("%d:%d", submissionUserID, submissionGroupID),
		WorkingDir: sourceDirectory, Environment: settings.Environment,
	})
	if err != nil {
		return fail("명령 만들기", err)
	}

	tail := &outputTail{}
	streamErr := executor.stream(runContext, execID, tail)
	result.Output, result.OutputTruncated = tail.result()

	// 끝의 차례(명세 §15 · §27): 러너의 오류 · 끊김 · 시간 초과는 여기서 stopped 가 가른다(스트림의 오류보다 먼저) —
	// 그 뒤의 차례(메모리 초과 → 빌드 실패 → 결과 파일)는 모은 증거로 verdict.Conclude 가 정한다.
	if streamErr != nil || runContext.Err() != nil {
		return fail("명령의 출력 읽기", streamErr)
	}
	switch exitCode, running, err := executor.Engine.ExecExitCode(runContext, execID); {
	case err != nil:
		result.ExitCodeUnknown = "엔진에 종료 코드를 묻지 못했다: " + err.Error()
	case running:
		result.ExitCodeUnknown = "출력이 끝났는데 엔진이 명령이 아직 돈다고 답했다"
	default:
		result.ExitCode = exitCode
	}
	state, err := executor.Engine.InspectContainer(runContext, containerID)
	if err != nil {
		return fail("컨테이너 조회", err)
	}
	ending := verdict.Ending{OOMKilled: state.OOMKilled, ExitCode: result.ExitCode, ExitCodeLowers: settings.ExitCodeLowers}
	if !ending.OOMKilled { // 메모리 초과면 파일을 꺼내지 않는다 — 판정이 정해져 있다
		if settings.BuildFailedMarker != "" {
			// 표식은 이미지의 고정 명령이 빌드 단계가 실패했을 때만 남긴다 — 출력의 글로 짐작하지 않는다(명세 §27).
			_, marked, err := executor.readFile(runContext, containerID, settings.BuildFailedMarker)
			if err == nil && !marked && runContext.Err() != nil {
				err = runContext.Err()
			}
			if err != nil {
				return fail("빌드 실패의 표식 꺼내기", err)
			}
			ending.BuildFailed = marked
		}
		document, readable, err := executor.readFile(runContext, containerID, settings.ResultPath)
		if err == nil && !readable && runContext.Err() != nil {
			err = runContext.Err() // 기한 · 끊김에 꺼내기가 잘렸다 — 결과 파일의 탓(no_result)이 아니다
		}
		if err != nil {
			return fail("결과 파일 꺼내기", err)
		}
		if readable {
			ending.Result = document
		}
	}
	var expected []string
	if parsed.Mode == submission.ModeJudge {
		expected = parsed.ExpectedTests
	}
	result.Status, result.Reason, result.Tests = verdict.Conclude(ending, settings.ReadResult, expected)
	return result
}

// runDeadline 은 벽시계의 마감 — 실행의 시작 + time_limit_seconds + 준비 여유. 빌드 · 테스트 단계(고정 명령 하나)가 이 마감 하나를 쓴다(설계 p7-5a I15).
func runDeadline(startedAt time.Time, timeLimitSeconds int) time.Time {
	return startedAt.Add(time.Duration(timeLimitSeconds)*time.Second + preparationAllowance)
}

// workVolumeDriverOptions 는 작업 볼륨(tmpfs)의 옵션 — 옵션을 만드는 유일한 곳이다. 볼륨 만들기(DriverOpts)와 컨테이너의 마운트(DriverConfig)가
// 이 값 하나를 함께 쓴다. noexec 는 언어 설정의 칸 하나로만 갈린다 — 테스트 실행 파일을 작업 자리에서 돌리는 언어(Go · Rust)만 뺀다(명세 12-23 덧붙임).
func workVolumeDriverOptions(runsWorkspaceExecutables bool) map[string]string {
	options := workVolumeBaseOptions
	if !runsWorkspaceExecutables {
		options += ",noexec"
	}
	return map[string]string{"type": "tmpfs", "device": "tmpfs", "o": options}
}

// containerConfiguration 은 컨테이너의 설정 — 모두 상수 · 언어 설정 · 러너의 설정에서 온다.
// 주 프로세스는 기다리기만 한다(sleep). 고정 명령은 파일을 넣은 뒤 exec 로 돈다.
func (executor *Executor) containerConfiguration(volumeName string, volumeOptions, labels map[string]string, image string, environment []string) map[string]any {
	hostConfiguration := map[string]any{
		"NetworkMode":    "none",
		"ReadonlyRootfs": true,
		"CapDrop":        []string{"ALL"},
		"SecurityOpt":    []string{"no-new-privileges"},
		"PidsLimit":      processLimit,
		"Memory":         memoryLimitBytes,
		"MemorySwap":     memoryLimitBytes,
		"NanoCpus":       cpuNanoUnits,
		"IpcMode":        "none", // /dev/shm 을 두지 않는다
		// 비정상 종료(abort · 스택 넘침)가 호스트의 코어 덤프 처리기를 부르지 않게 한다. 호스트의 core_pattern 이 파이프(Ubuntu 의 apport)이면
		// 커널은 한도 0 을 보지 않고 처리기를 호스트의 root 로 띄운다 — 한도가 정확히 1 일 때만 띄우지 않는다(커널 fs/coredump.c 의 재귀 막기 · 실측).
		// 그래서 고정 명령에서도 ulimit -c 0 을 부르지 않는다. 제출 코드가 스스로 한도를 0 으로 낮추면 다시 불린다(README "받아들인 위험").
		"Ulimits":    []map[string]any{{"Name": "core", "Soft": coreLimitBytes, "Hard": coreLimitBytes}},
		"Privileged": false,
		"LogConfig":  map[string]any{"Type": "json-file", "Config": map[string]string{"max-size": containerLogMaxSize, "max-file": "1"}},
		"Mounts": []map[string]any{{
			"Type": "volume", "Source": volumeName, "Target": workDirectory,
			// 표지와 볼륨의 옵션을 마운트에도 싣는다 — 러너가 끊고 볼륨을 지운 뒤에 엔진이 컨테이너를 만들면 엔진이 이 이름의 볼륨을 다시 만드는데,
			// 그때도 표지가 붙어 1분마다의 정리가 고를 수 있고(명세 §18) 같은 옵션의 tmpfs 다(§27 지적 7 — DriverConfig 가 없으면 엔진 기본의
			// 옵션 없는 볼륨이다, 실측). 볼륨이 이미 있으면 엔진은 이 표지 · 옵션을 쓰지 않는다(있는 볼륨의 것이 이긴다).
			"VolumeOptions": map[string]any{
				"NoCopy": true, "Labels": labels,
				"DriverConfig": map[string]any{"Name": "local", "Options": volumeOptions},
			},
		}},
	}
	if executor.Runtime != "" {
		hostConfiguration["Runtime"] = executor.Runtime
	}
	return map[string]any{
		"Image":           image,
		"Entrypoint":      []string{"sleep"},
		"Cmd":             []string{"infinity"},
		"User":            fmt.Sprintf("%d:%d", submissionUserID, submissionGroupID),
		"Env":             environment,
		"Labels":          labels,
		"NetworkDisabled": true,
		"AttachStdin":     false,
		"AttachStdout":    false,
		"AttachStderr":    false,
		"Tty":             false,
		"HostConfig":      hostConfiguration,
	}
}

// stream 은 명령을 시작하고 출력이 끝날 때까지 읽는다. 기한이 지나거나 요청이 끊기면 읽기를 멈춘다 —
// 컨테이너는 Run 의 뒷정리가 강제로 지우며 죽인다(그 안의 프로세스가 모두 끝난다).
func (executor *Executor) stream(runContext context.Context, execID string, tail *outputTail) error {
	output, err := executor.Engine.StartExec(runContext, execID)
	if err != nil {
		return err
	}
	defer output.Close()
	return copyMultiplexed(tail, output)
}

// readFile 은 컨테이너 안의 파일 하나(결과 파일 · 빌드 실패의 표식)를 꺼낸다. 없음 · 일반 파일이 아님 · 1MB 초과는 readable=false(오류가 아니다).
// 엔진이 404 가 아닌 오류로 답하면 err.
func (executor *Executor) readFile(runContext context.Context, containerID, path string) (document []byte, readable bool, err error) {
	archive, err := executor.Engine.GetArchive(runContext, containerID, path)
	if errors.Is(err, engine.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer archive.Close()
	reader := tar.NewReader(archive)
	header, err := reader.Next()
	if err != nil {
		return nil, false, nil // 빈 tar · 깨진 tar
	}
	if header.Typeflag != tar.TypeReg || header.Size > MaxResultFileBytes {
		return nil, false, nil
	}
	document, err = io.ReadAll(io.LimitReader(reader, MaxResultFileBytes+1))
	if err != nil || int64(len(document)) != header.Size {
		return nil, false, nil
	}
	return document, true, nil
}

// changeEngine 은 엔진의 상태를 바꾸는 호출 하나를 요청의 취소와 무관한 맥락(자체 기한 engineChangeTimeout)에서 끝까지 부른다(명세 §17).
// 단순화: 엔진이 engineChangeTimeout 안에 답하지 않으면 그 호출은 끊긴다 — 러너는 곧바로 쥔 이름으로 지우기를 부르지만
// 그 뒤에 엔진이 만든 컨테이너와, 그 컨테이너를 만들며 엔진이 다시 만든 볼륨(마운트에 실은 표지가 붙는다)은 남는다.
// 둘 다 표지(runner.owner · runner.created)와 이름(runner-)으로 1분마다의 정리가 7분 뒤 지운다.
// 다시 만들어진 볼륨은 마운트에 실은 옵션(DriverConfig)대로 같은 옵션의 tmpfs 다(그 컨테이너는 러너가 시작하지 않는다).
// 엔진이 15초 넘게 붙잡히는 일이 잦아지면 기한을 다시 본다.
func changeEngine(call func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), engineChangeTimeout)
	defer cancel()
	return call(ctx)
}

func runnerError(step string, err error) Result {
	return Result{Status: verdict.StatusRunnerError, Reason: "engine_error", Detail: step + ": " + err.Error(), ExitCode: -1}
}

// stopped 는 단계의 오류를 끝으로 바꾼다 — 요청이 끊겼으면 Interrupted, 기한이 지나 멈췄으면 timeout, 그 밖은 runner_error.
func stopped(runContext, requestContext context.Context, step string, err error) Result {
	if interruptedResult, isInterrupted := Interrupted(requestContext); isInterrupted {
		return interruptedResult
	}
	if errors.Is(runContext.Err(), context.DeadlineExceeded) {
		return Result{Status: verdict.StatusTimeout, ExitCode: -1}
	}
	return runnerError(step, err)
}

// Interrupted 는 요청이 끊겼는가와 그 끝 — 끊긴 까닭을 가르는 한 곳(명세 §16 · §17: 실행 앞 단계의 httpapi 도 이것을 쓴다).
// 러너가 내려가는 중이면 503 으로 답할 runner_error(shutting_down), 클라이언트가 끊었으면 Cancelled(답하지 않는다).
func Interrupted(requestContext context.Context) (Result, bool) {
	if requestContext.Err() == nil {
		return Result{}, false
	}
	if errors.Is(context.Cause(requestContext), ErrShuttingDown) {
		return Result{Status: verdict.StatusRunnerError, Reason: ReasonShuttingDown, Detail: "러너가 내려가는 중이라 실행을 멈췄다", ExitCode: -1}, true
	}
	return Result{Status: verdict.StatusRunnerError, Cancelled: true, Detail: "요청이 끊겼다", ExitCode: -1}, true
}
