package execution

import (
	"context"
	"log"
	"strconv"
	"strings"
	"sync"
	"time"

	"runner/internal/engine"
)

// 뒷정리(명세 §14 "끝내기" · §15 "뒷정리").
const (
	removeAttempts     = 3
	removeTimeout      = 10 * time.Second // 지우기 한 번의 기한(요청의 취소와 무관)
	removeRetryPause   = time.Second
	staleAfter         = 7 * time.Minute // 가장 긴 실행 300초 + 여유 — 이보다 오래된 자기 것만 지운다
	SweepInterval      = time.Minute
	sweepListTimeout   = 30 * time.Second
	ownerLabelSelector = LabelOwner + "=" + OwnerValue
)

// LongestWindDown 은 끊긴 실행 하나가 뒷정리를 마치기까지의 가장 긴 시간(명세 §17 "내려갈 때의 뒷정리"):
// 끊길 때 돌던 엔진의 상태를 바꾸는 호출 하나(engineChangeTimeout) + 컨테이너 · 볼륨 지우기 각각 removeAttempts 번
// (한 번의 기한 removeTimeout + 사이의 쉼). 지금 값으로 15 + 2×(3×10 + 2×1) = 79초.
// 러너가 내려가는 기한(cmd/runner)은 이보다 길고, compose 의 stop_grace_period 는 그보다 길다(README "띄우기").
const LongestWindDown = engineChangeTimeout + 2*(removeAttempts*removeTimeout+(removeAttempts-1)*removeRetryPause)

// Cleaner 는 실행의 컨테이너 · 볼륨을 지우고, 남은 자기 것을 1분마다 지운다.
// 지우지 못한 컨테이너는 leaked 에 남아 /health 의 leaked_containers 로 보인다(다음 정리가 지우면 빠진다).
type Cleaner struct {
	Engine *engine.Client
	Logger *log.Logger
	Now    func() time.Time

	mutex  sync.Mutex
	leaked map[string]bool // 컨테이너 이름
}

// LeakedContainers 는 지우지 못하고 남은 자기 컨테이너의 수.
func (cleaner *Cleaner) LeakedContainers() int {
	cleaner.mutex.Lock()
	defer cleaner.mutex.Unlock()
	return len(cleaner.leaked)
}

func (cleaner *Cleaner) markLeaked(containerName string, leaked bool) {
	cleaner.mutex.Lock()
	defer cleaner.mutex.Unlock()
	if cleaner.leaked == nil {
		cleaner.leaked = map[string]bool{}
	}
	if leaked {
		cleaner.leaked[containerName] = true
	} else {
		delete(cleaner.leaked, containerName)
	}
}

// retry 는 action 을 3번까지 해 본다 — 매번 요청과 무관한 새 기한으로.
func retry(action func(ctx context.Context) error) error {
	var err error
	for attempt := 1; attempt <= removeAttempts; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), removeTimeout)
		err = action(ctx)
		cancel()
		if err == nil {
			return nil
		}
		if attempt < removeAttempts {
			time.Sleep(removeRetryPause)
		}
	}
	return err
}

// RemoveRun 은 실행 하나가 만들기를 부른 컨테이너와 볼륨을 지운다 — 응답을 잃어 만들어졌는지 모르는 것도
// 정해 둔 이름으로 지운다(이미 없으면 엔진의 404 라 오류가 아니다). 이름이 비면 만들기를 부르지 않은 것이다.
// containerID 를 받았으면 ID 로, 아니면 이름으로 지운다.
func (cleaner *Cleaner) RemoveRun(containerID, containerName, volumeName string) {
	if containerName != "" {
		target := containerName
		if containerID != "" {
			target = containerID
		}
		if err := retry(func(ctx context.Context) error { return cleaner.Engine.RemoveContainer(ctx, target) }); err != nil {
			cleaner.markLeaked(containerName, true)
			cleaner.Logger.Printf("ERROR 컨테이너를 %d번 지우지 못했다(1분마다의 정리가 다시 지운다) container=%s: %v", removeAttempts, containerName, err)
		}
	}
	if volumeName == "" {
		return
	}
	if err := retry(func(ctx context.Context) error { return cleaner.Engine.RemoveVolume(ctx, volumeName) }); err != nil {
		cleaner.Logger.Printf("ERROR 볼륨을 %d번 지우지 못했다(1분마다의 정리가 다시 지운다) volume=%s: %v", removeAttempts, volumeName, err)
	}
}

// OwnContainers 는 지금 엔진에 있는 자기 표지의 컨테이너 수(멈춘 것 · 러너가 만들지 않은 것 · 다시 뜨기 전의 고아 포함 — 명세 §16).
func (cleaner *Cleaner) OwnContainers(ctx context.Context) (int, error) {
	containers, err := cleaner.Engine.ListContainers(ctx, ownerLabelSelector)
	return len(containers), err
}

// isStale 은 표지 runner.created(유닉스 초)가 7분 넘게 지났는가. 표지가 없거나 읽을 수 없으면 false(건드리지 않는다).
func (cleaner *Cleaner) isStale(labels map[string]string) bool {
	if labels[LabelOwner] != OwnerValue {
		return false
	}
	createdSeconds, err := strconv.ParseInt(labels[LabelCreated], 10, 64)
	if err != nil {
		return false
	}
	return cleaner.Now().Sub(time.Unix(createdSeconds, 0)) > staleAfter
}

// Sweep 은 자기 표지가 붙고 이름이 runner- 로 시작하며 만든 지 7분이 넘은 컨테이너와 볼륨을 지운다.
// 다른 인스턴스가 지금 돌리는 것(7분 안)과 표지가 없거나 다른 것은 건드리지 않는다. prune 을 쓰지 않는다.
func (cleaner *Cleaner) Sweep() {
	listContext, cancel := context.WithTimeout(context.Background(), sweepListTimeout)
	containers, err := cleaner.Engine.ListContainers(listContext, ownerLabelSelector)
	cancel()
	if err != nil {
		cleaner.Logger.Printf("ERROR 정리: 컨테이너 목록을 읽지 못했다: %v", err)
	} else {
		for _, container := range containers {
			name := containerName(container.Names)
			if !strings.HasPrefix(name, namePrefix) || !cleaner.isStale(container.Labels) {
				continue
			}
			if err := retry(func(ctx context.Context) error { return cleaner.Engine.RemoveContainer(ctx, container.ID) }); err != nil {
				cleaner.markLeaked(name, true)
				cleaner.Logger.Printf("ERROR 정리: 오래된 컨테이너를 %d번 지우지 못했다 container=%s: %v", removeAttempts, name, err)
				continue
			}
			cleaner.markLeaked(name, false)
			cleaner.Logger.Printf("INFO 정리: 7분이 넘은 자기 컨테이너를 지웠다 container=%s", name)
		}
	}

	listContext, cancel = context.WithTimeout(context.Background(), sweepListTimeout)
	volumes, err := cleaner.Engine.ListVolumes(listContext, ownerLabelSelector)
	cancel()
	if err != nil {
		cleaner.Logger.Printf("ERROR 정리: 볼륨 목록을 읽지 못했다: %v", err)
		return
	}
	for _, volume := range volumes {
		if !strings.HasPrefix(volume.Name, namePrefix) || !cleaner.isStale(volume.Labels) {
			continue
		}
		if err := retry(func(ctx context.Context) error { return cleaner.Engine.RemoveVolume(ctx, volume.Name) }); err != nil {
			cleaner.Logger.Printf("ERROR 정리: 오래된 볼륨을 지우지 못했다 volume=%s: %v", volume.Name, err)
			continue
		}
		cleaner.Logger.Printf("INFO 정리: 7분이 넘은 자기 볼륨을 지웠다 volume=%s", volume.Name)
	}
}

// SweepEvery 는 ctx 가 끝날 때까지 지금과 interval 마다 Sweep 을 돈다.
func (cleaner *Cleaner) SweepEvery(ctx context.Context, interval time.Duration) {
	cleaner.Sweep()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			cleaner.Sweep()
		}
	}
}

// containerName 은 엔진의 Names(`/runner-…`)에서 앞의 `/` 를 뗀 첫 이름.
func containerName(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return strings.TrimPrefix(names[0], "/")
}
