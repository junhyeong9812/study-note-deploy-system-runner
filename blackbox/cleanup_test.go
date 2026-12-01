package blackbox_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"
)

// 명세 §2 "끝나면(시간 초과 포함) 컨테이너와 그 파일을 남기지 않는다" · §14 "어떤 끝에서도 그 컨테이너를 지운다".
// 지우기는 응답보다 먼저 끝난다(TESTING.md "정한 것") — 응답을 받은 바로 그때 0 이어야 한다.
func TestCleanup_정상_실패_시간초과_뒤에_러너의_컨테이너가_0이다(t *testing.T) {
	r := shared(t)
	cases := []struct {
		name   string
		files  string
		tests  string
		limit  int
		status string
	}{
		{"정상", "tiny/solution", "tiny/tests", 20, "passed"},
		{"실패", "tiny/starter", "tiny/tests", 20, "failed"},
		{"시간 초과", "tiny/solution", "iso/spin/tests", 1, "timeout"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := r.run(t, runReq{Mode: "baseline", Files: dir(t, c.files), Tests: dir(t, c.tests), Limit: c.limit})
			expectStatus(t, got, c.status, 200)
			if left := ownContainers(); len(left) != 0 {
				t.Fatalf("응답을 받았는데 러너의 컨테이너가 남아 있다: %v", left)
			}
		})
	}
}

// 명세 §14 "요청이 끊김 … 에서도 그 컨테이너를 지운다" · §15 "지우기는 요청의 취소와 무관한 맥락에서".
func TestCleanup_클라이언트가_중간에_끊어도_컨테이너를_지운다(t *testing.T) {
	r := shared(t)
	body, _ := json.Marshal(runReq{Mode: "baseline", Files: []file{f("answer.py", "SECONDS = 40\n")}, Tests: dir(t, "judge/sleep/tests"), Limit: 60}.body())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = r.postRaw(ctx, "/runs", body, map[string]string{"X-Runner-Secret": r.secret})
	}()
	waitFor(t, 20*time.Second, "실행이 시작되고 컨테이너가 생긴다", func() bool {
		return num(r.health(t)["running"]) == 1 && len(ownContainers()) > 0
	})
	time.Sleep(time.Second)
	cancel()
	<-done
	waitNoOwnContainers(t, 10*time.Second)
	waitFor(t, 10*time.Second, "running 이 0 으로 돌아온다", func() bool { return num(r.health(t)["running"]) == 0 })
	healthyAfter(t, r)
}

// createLabeled 는 시험용 컨테이너를 직접 만든다(시작하지 않는다 · 끝나면 지운다). labels 가 nil 이면 표지 없이.
func createLabeled(t *testing.T, name string, labels map[string]string) {
	t.Helper()
	args := []string{"create", "--name", name}
	for k, v := range labels {
		args = append(args, "--label", k+"="+v)
	}
	args = append(args, testImage, "sleep", "1")
	if out, err := dockerOut(args...); err != nil {
		t.Fatalf("docker create %s: %v %s", name, err, out)
	}
	t.Cleanup(func() { _, _ = dockerOut("rm", "-f", "-v", name) })
}

func exists(name string) bool {
	_, err := dockerOut("inspect", "--format", "{{.Id}}", name)
	return err == nil
}

func ownLabels(age time.Duration) map[string]string {
	return map[string]string{labelOwner: ownerValue, labelCreated: strconv.FormatInt(time.Now().Add(-age).Unix(), 10)}
}

// 명세 §14 "러너가 뜰 때 자기 표지(label)가 붙은 남은 컨테이너를 지운다(자기 것만 — 이름 · 표지로 고른다 · prune 없음)" ·
// §15 "자기 표지가 붙고 만든 지 7분이 넘은 컨테이너만 지운다 — 다른 인스턴스가 지금 돌리는 것은 건드리지 않는다".
// 만든 시각은 표지 runner.created(유닉스 초)로 본다(TESTING.md "정한 것").
func TestCleanup_뜰_때_7분이_넘은_자기_컨테이너만_지운다(t *testing.T) {
	id := randHex(4)
	old := "runner-run-bbold-" + id
	fresh := "runner-run-bbfresh-" + id
	justUnder := "runner-run-bbunder-" + id
	unlabeled := "runner-run-bbnolabel-" + id
	other := "runner-run-bbother-" + id
	createLabeled(t, old, ownLabels(8*time.Minute))
	createLabeled(t, fresh, ownLabels(time.Minute))
	createLabeled(t, justUnder, ownLabels(6*time.Minute+30*time.Second))
	createLabeled(t, unlabeled, nil)
	createLabeled(t, other, map[string]string{labelOwner: "someone-else", labelCreated: strconv.FormatInt(time.Now().Add(-time.Hour).Unix(), 10)})

	r := startRunner(t, nil)
	waitFor(t, 15*time.Second, "7분이 넘은 자기 컨테이너가 지워진다", func() bool { return !exists(old) })
	time.Sleep(2 * time.Second)
	for _, keep := range []string{fresh, justUnder, unlabeled, other} {
		if !exists(keep) {
			t.Errorf("%s 가 지워졌다 — 7분이 넘은 자기 것만 지워야 한다", keep)
		}
	}
	healthyAfter(t, r)
}

// 명세 §15 "뜰 때와 1분마다" 정리한다.
func TestCleanup_도는_중에도_1분마다_오래된_자기_컨테이너를_지운다(t *testing.T) {
	r := startRunner(t, nil)
	name := fmt.Sprintf("runner-run-bbperiodic-%s", randHex(4))
	createLabeled(t, name, ownLabels(10*time.Minute))
	waitFor(t, 75*time.Second, "1분마다의 정리가 오래된 컨테이너를 지운다", func() bool { return !exists(name) })
	if !r.alive() {
		t.Fatal("러너가 죽었다")
	}
}
