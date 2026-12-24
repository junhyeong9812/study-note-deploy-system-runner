package blackbox_test

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"
)

// 설계 I1 · I2 · I3 · I4 · Q1: 작업 볼륨의 옵션은 언어 설정의 칸 하나로만 갈리고(Go 와 Rust(P7-5b)만 noexec 없음 · 나머지 다섯은 글자까지 그대로), 엔진이 볼륨을
// 다시 만들어도 같은 옵션이며 표지가 붙는다. 실제 Docker 로 본다(가짜 엔진의 단위 시험은 internal/execution/volume_options_test.go).

const (
	volumeOptionsWithNoexec    = "size=64m,mode=0755,uid=0,gid=0,nosuid,nodev,noexec"
	volumeOptionsWithoutNoexec = "size=64m,mode=0755,uid=0,gid=0,nosuid,nodev"
)

// volumeOptionsOf 는 볼륨의 Options(docker volume inspect). 볼륨이 없으면 ok=false.
func volumeOptionsOf(name string) (options map[string]string, ok bool) {
	out, err := dockerOut("volume", "inspect", "--format", "{{json .Options}}", name)
	if err != nil {
		return nil, false
	}
	if json.Unmarshal([]byte(out), &options) != nil {
		return nil, false
	}
	return options, true
}

// watchWorkVolumes 는 fn 이 도는 동안 새로 생긴 runner-work-* 볼륨의 Options 를 처음 본 대로 모은다(50ms 마다).
func watchWorkVolumes(t *testing.T, fn func()) map[string]map[string]string {
	t.Helper()
	before := map[string]bool{}
	_, volumes := namedNow(t)
	for _, name := range volumes {
		before[name] = true
	}
	seen := map[string]map[string]string{}
	var mutex sync.Mutex
	done := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			out, _ := dockerOut("volume", "ls", "--format", "{{.Name}}")
			for _, name := range strings.Fields(out) {
				if !strings.HasPrefix(name, workVolumePrefix) || before[name] {
					continue
				}
				mutex.Lock()
				_, already := seen[name]
				mutex.Unlock()
				if already {
					continue
				}
				if options, ok := volumeOptionsOf(name); ok {
					mutex.Lock()
					seen[name] = options
					mutex.Unlock()
				}
			}
			select {
			case <-done:
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
	}()
	fn()
	close(done)
	<-watched
	return seen
}

// 깨지면 빨강: 다섯 언어 하나의 옵션에서 noexec 를 빼면 그 언어 · Go · Rust 에 noexec 를 붙이면(그때 그 언어는 결과가 없어 passed 도 아니다) · 옵션의 글자를 바꾸면.
func TestVolume_작업_볼륨의_옵션은_Go와_Rust만_noexec가_없고_다섯_언어는_글자까지_그대로다(t *testing.T) {
	ensureNodeImage(t)
	ensureJVMImage(t)
	ensureGoImage(t)
	ensureRustImage(t)
	r := startRunner(t, func(env map[string]string) {
		env["RUNNER_LANGUAGES"] = "python,javascript,typescript,java,kotlin,go,rust"
		env["RUNNER_IMAGE_NODE"] = nodeImage
		env["RUNNER_IMAGE_JVM"] = jvmImage
		env["RUNNER_IMAGE_GO"] = goImage
		env["RUNNER_IMAGE_RUST"] = rustImage
	})
	cases := []struct {
		language string
		files    []file
		tests    []file
		options  string
	}{
		{pythonLang, dir(t, "tiny/solution"), merge(dir(t, "tiny/tests"), dir(t, "volume/python")...), volumeOptionsWithNoexec},
		{javascriptLang, dir(t, "node/js/solution"), merge(dir(t, "node/js/tests"), dir(t, "volume/javascript")...), volumeOptionsWithNoexec},
		{typescriptLang, dir(t, "node/ts/solution"), merge(dir(t, "node/ts/tests"), dir(t, "volume/typescript")...), volumeOptionsWithNoexec},
		{javaLang, dir(t, "jvm/java/solution"), merge(dir(t, "jvm/java/tests"), dir(t, "volume/java")...), volumeOptionsWithNoexec},
		{kotlinLang, dir(t, "jvm/kotlin/solution"), merge(dir(t, "jvm/kotlin/tests"), dir(t, "volume/kotlin")...), volumeOptionsWithNoexec},
		{goLang, dir(t, "go/lru/solution"), merge(dir(t, "go/lru/tests"), dir(t, "volume/go")...), volumeOptionsWithoutNoexec},
		{rustLang, dir(t, "rust/lru/solution"), merge(dir(t, "rust/lru/tests"), dir(t, "volume/rust")...), volumeOptionsWithoutNoexec},
	}
	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			var got runResp
			seen := watchWorkVolumes(t, func() {
				got = r.runLang(t, langReq{Language: c.language, Mode: "baseline", Files: c.files, Tests: c.tests, Limit: jvmTimeLimit})
			})
			expectStatus(t, got, "passed", 200)
			if len(seen) != 1 {
				t.Fatalf("실행 도중 본 runner-work-* 볼륨 %d개(%v), want 1", len(seen), seen)
			}
			for name, options := range seen {
				want := map[string]string{"type": "tmpfs", "device": "tmpfs", "o": c.options}
				if len(options) != len(want) || options["type"] != want["type"] || options["device"] != want["device"] || options["o"] != want["o"] {
					t.Fatalf("볼륨 %s 의 Options = %v, want %v", name, options, want)
				}
			}
		})
	}
}

// I3 · I4 · Q1 · 명세 §27 지적 7 "엔진이 볼륨을 다시 만드는 길도 같은 옵션을 받는지 격리 시험에 넣는다": 컨테이너 만들기를 20초 늦춰(러너의 자체 기한
// 15초보다 길게) 러너가 끊고 볼륨을 지운 뒤에 엔진이 만들게 한다 → 엔진이 다시 만든 runner-work-* 볼륨의 Options 가 그 언어의 옵션과 같고 표지가 붙는다.
// review3_test.go 의 TestCleanup_엔진이_컨테이너_만들기를_늦게_끝내… 와 같은 꼴을 Python · Go 로.
// 깨지면 빨강: 마운트의 VolumeOptions 에서 DriverConfig 를 빼면 다시 만든 볼륨의 Options 가 null(엔진 기본 — 고치기 전의 코드에서 빨강).
func TestVolume_엔진이_다시_만든_작업_볼륨도_같은_옵션과_표지를_받는다(t *testing.T) {
	ensureGoImage(t)
	cases := []struct {
		language string
		files    []file
		tests    []file
		options  string
	}{
		{pythonLang, dir(t, "tiny/solution"), dir(t, "tiny/tests"), volumeOptionsWithNoexec},
		{goLang, dir(t, "go/lru/solution"), dir(t, "go/lru/tests"), volumeOptionsWithoutNoexec},
	}
	for _, c := range cases {
		t.Run(c.language, func(t *testing.T) {
			newNow := namedBaseline(t)
			e := newFaultEngine(t, faultNone)
			removeLeftoversAfter(t, e)
			r := startRunner(t, func(env map[string]string) {
				env["RUNNER_DOCKER_SOCKET"] = e.sock
				goEnv(env)
			})
			e.setFault(faultCreateLate) // 뜬 뒤에 켠다
			t0 := time.Now()
			got := r.runLang(t, langReq{Language: c.language, Mode: "baseline", Files: c.files, Tests: c.tests, Limit: goTimeLimit})
			t.Logf("응답(%v): %s", time.Since(t0).Round(time.Millisecond), got)
			if e.hit(faultCreateLate) == 0 {
				t.Fatalf("전제가 틀렸다 — 러너가 컨테이너 만들기를 부르지 않았다(늦출 것이 없었다)\n%s", e)
			}
			waitFor(t, 30*time.Second, "가짜 엔진이 늦춘 컨테이너 만들기를 엔진에 넘긴다", func() bool { return e.hit("create-late-forwarded") > 0 })
			if e.hit("create-late-created") == 0 {
				t.Fatalf("전제가 틀렸다 — 늦게 넘긴 컨테이너 만들기를 엔진이 201 로 받지 않았다\n%s", e)
			}
			time.Sleep(time.Second)
			_, volumes := newNow()
			if len(volumes) == 0 {
				t.Fatalf("전제가 틀렸다 — 엔진이 다시 만든 runner-work-* 볼륨이 없다\n%s", e)
			}
			for _, name := range volumes {
				options, ok := volumeOptionsOf(name)
				if !ok || options["type"] != "tmpfs" || options["device"] != "tmpfs" || options["o"] != c.options {
					t.Errorf("다시 만든 볼륨 %s 의 Options = %v, want type tmpfs · device tmpfs · o %q(볼륨 만들기와 같은 옵션)", name, options, c.options)
				}
				owner, err := dockerOut("volume", "inspect", "--format", `{{index .Labels "`+labelOwner+`"}}`, name)
				if err != nil || owner != ownerValue {
					t.Errorf("다시 만든 볼륨 %s 에 러너의 표지가 없다(%q %v)", name, owner, err)
				}
			}
		})
	}
}
