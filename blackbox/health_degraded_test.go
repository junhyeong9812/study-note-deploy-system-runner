package blackbox_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 명세 §16 "헬스가 거짓 정상을 말하지 않는다": 엔진에 닿지 못하거나 이미지가 없으면 /health 는 503 과 status "degraded" ·
// engine_reachable · image_present. 정상이면 200 ok. own_containers = 지금 엔진에 있는 자기 표지의 컨테이너 수(멈춘 것 포함).
func TestHealth_엔진에_닿지_못하면_503_degraded이고_engine_reachable_false(t *testing.T) {
	d, err := os.MkdirTemp("", "rbb-nosock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	r := startRunner(t, func(env map[string]string) { env["RUNNER_DOCKER_SOCKET"] = filepath.Join(d, "no-such.sock") })
	code, m, _ := r.get(t, "/health", nil)
	if code != 503 || m["status"] != "degraded" || m["engine_reachable"] != false {
		t.Fatalf("/health = %d %v, want 503 · status degraded · engine_reachable false", code, m)
	}
}

func TestHealth_이미지가_없으면_503_degraded이고_image_present_false(t *testing.T) {
	r := startRunner(t, func(env map[string]string) { env["RUNNER_IMAGE_PYTHON"] = "runner-python:missing-" + randHex(4) })
	code, m, _ := r.get(t, "/health", nil)
	if code != 503 || m["status"] != "degraded" || m["image_present"] != false || m["engine_reachable"] != true {
		t.Fatalf("/health = %d %v, want 503 · status degraded · image_present false · engine_reachable true", code, m)
	}
}

func TestHealth_정상이면_200_ok이고_own_containers는_엔진에_있는_자기_표지의_컨테이너_수(t *testing.T) {
	r := startRunner(t, nil)
	code, m, _ := r.get(t, "/health", nil)
	if code != 200 || m["status"] != "ok" || m["engine_reachable"] != true || m["image_present"] != true {
		t.Fatalf("/health = %d %v, want 200 · status ok · engine_reachable true · image_present true", code, m)
	}
	n, ok := m["own_containers"].(float64)
	if !ok {
		t.Fatalf("own_containers 가 수가 아니다: %v", m)
	}
	before := len(ownContainers())
	if int(n) != before {
		t.Fatalf("own_containers = %v, want %d (엔진에 있는 자기 표지의 컨테이너 수)", n, before)
	}

	// 러너가 만들지 않은(다시 뜨기 전의 고아 같은) 자기 표지의 컨테이너 하나 — 7분이 안 되어 정리가 지우지 않는다.
	createLabeled(t, "runner-run-bbhealth-"+randHex(4), ownLabels(time.Minute))
	waitFor(t, 10*time.Second, "own_containers 가 하나 는다", func() bool {
		_, m, _ := r.get(t, "/health", nil)
		v, _ := m["own_containers"].(float64)
		return int(v) == before+1
	})
}
