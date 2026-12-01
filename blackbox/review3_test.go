package blackbox_test

// 명세 §18(P1-3 리뷰 3차의 반영)의 "지금 고친다" 두 줄을 지키는 테스트.
// 가짜 엔진 = faultengine_test.go(§18 로 고장 하나를 더함: create-late).

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 명세 §18 "엔진이 컨테이너 만들기를 15초 넘게 붙잡으면 표지 없는 볼륨이 영영 남는다":
// 컨테이너 만들기를 20초 늦춰(러너의 자체 기한 15초보다 길게) 러너가 끊은 뒤에 엔진이 만들게 한다 → 엔진이 그 마운트의 볼륨을
// 다시 만들어도 이름이 runner-work- 인 볼륨에는 모두 러너의 표지가 붙어 있다(1분마다의 정리가 7분 뒤 지울 수 있다 — 7분은 기다리지 않는다).
// 남은 runner-run- 컨테이너에도 표지가 있다. 끝에 그 컨테이너 · 볼륨을 이름으로 직접 지운다(namedBaseline).
func TestCleanup_엔진이_컨테이너_만들기를_늦게_끝내_다시_생긴_볼륨에도_러너의_표지가_붙는다(t *testing.T) {
	newNow := namedBaseline(t)
	e, r := faultRunner(t, faultNone)
	e.setFault(faultCreateLate) // 뜬 뒤에 켠다
	q := tinyPass()
	q.Files, q.Tests = dir(t, "tiny/solution"), dir(t, "tiny/tests")
	t0 := time.Now()
	got := r.run(t, q)
	t.Logf("응답(%v): %s", time.Since(t0).Round(time.Millisecond), got)
	if e.hit(faultCreateLate) == 0 {
		t.Fatalf("전제가 틀렸다 — 러너가 컨테이너 만들기를 부르지 않았다(늦출 것이 없었다)\n%s", e)
	}
	waitFor(t, 30*time.Second, "가짜 엔진이 늦춘 컨테이너 만들기를 엔진에 넘긴다", func() bool { return e.hit("create-late-forwarded") > 0 })
	if e.hit("create-late-created") == 0 {
		t.Fatalf("전제가 틀렸다 — 늦게 넘긴 컨테이너 만들기를 엔진이 201 로 받지 않았다\n%s", e)
	}
	time.Sleep(time.Second)
	cs, vs := newNow()
	t.Logf("늦게 만들어진 뒤 이름으로 센 것: 컨테이너 %v · 볼륨 %v\n%s", cs, vs, e)
	for _, v := range vs {
		out, err := dockerOut("volume", "inspect", "--format", `{{index .Labels "`+labelOwner+`"}}`, v)
		if err != nil {
			t.Errorf("볼륨 %s 를 보지 못했다: %v %s", v, err, out)
		} else if out != ownerValue {
			t.Errorf("볼륨 %s 에 러너의 표지(%s=%s)가 없다(%q) — 표지로 고르는 정리가 영영 보지 못한다", v, labelOwner, ownerValue, out)
		}
	}
	for _, c := range cs {
		out, err := dockerOut("inspect", "--format", `{{index .Config.Labels "`+labelOwner+`"}}`, c)
		if err != nil {
			t.Errorf("컨테이너 %s 를 보지 못했다: %v %s", c, err, out)
		} else if out != ownerValue {
			t.Errorf("컨테이너 %s 에 러너의 표지(%s=%s)가 없다(%q)", c, labelOwner, ownerValue, out)
		}
	}
}

// 명세 §18 "하루 파일의 끝이 줄바꿈 없이 깨져 있으면 다음에 쓰는 줄이 이어 붙어 함께 버려진다":
// README 에 공개된 꼴(usage-YYYY-MM-DD.log · `start <초>` · `end <초> <status>` 줄)로 맞는 실행 둘을 적고 끝에 줄바꿈 없는 `xx` 를 붙인다
// → 러너를 띄워 실행 하나 → 내림 → 다시 띄움 → /usage 의 today.total 이 3(깨진 조각에 이어 붙은 뒤의 실행이 버려지면 2).
// 날짜는 오늘(이 PC 의 지역 시각과 UTC 모두)에 넣어 러너가 쓰는 시간대에 기대지 않는다.
func TestUsage_하루_파일의_끝이_줄바꿈_없이_깨져_있어도_그_뒤의_실행은_세어진다(t *testing.T) {
	state := t.TempDir()
	ts := time.Now().Add(-time.Minute).Unix()
	content := fmt.Sprintf("start %d\nend %d passed\nstart %d\nend %d passed\nxx", ts, ts, ts, ts)
	seen := map[string]bool{}
	for _, loc := range []*time.Location{time.Local, time.UTC} {
		name := "usage-" + time.Now().In(loc).Format("2006-01-02") + ".log"
		if seen[name] {
			continue
		}
		seen[name] = true
		if err := os.WriteFile(filepath.Join(state, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hdr := map[string]string{"X-Runner-Settings-Secret": "set-" + randHex(16)}
	env := func(env map[string]string) {
		env["RUNNER_STATE_DIR"] = state
		env["RUNNER_SETTINGS_SECRET"] = hdr["X-Runner-Settings-Secret"]
	}
	total := func(r *runner) float64 {
		code, m, _ := r.get(t, "/usage", hdr)
		if code != 200 {
			t.Fatalf("/usage = %d, want 200", code)
		}
		today, _ := m["today"].(map[string]any)
		return num(today["total"])
	}

	r1 := startRunner(t, env)
	if n := total(r1); n != 2 {
		t.Fatalf("전제가 틀렸다 — 적어 둔 맞는 실행 둘이 세어지지 않았다: today.total = %v, want 2(README 의 꼴 · 날짜를 다시 봐야 한다)\n%s", n, tail(r1.out.String(), 1500))
	}
	healthyAfter(t, r1)
	r1.stop()

	r2 := startRunner(t, env)
	n := total(r2)
	var files []string
	for name := range seen {
		b, _ := os.ReadFile(filepath.Join(state, name))
		files = append(files, fmt.Sprintf("%s:\n%s", name, b))
	}
	if n != 3 {
		t.Errorf("다시 띄운 뒤 today.total = %v, want 3(깨진 끝 뒤에 쓴 실행이 버려졌다)\n하루 파일:\n%s\n출력:\n%s", n, strings.Join(files, "\n"), tail(r2.out.String(), 1500))
	}
}
