package blackbox_test

import (
	"strings"
	"testing"
	"time"
)

// 계약 6: JVM 의 실행에서도 격리는 지금(Python · Node)과 같다 — isolation_test.go · node_isolation_test.go 의 탐침을 JUnit 으로 옮긴 것
// (testdata/jvm/iso/*). 첫 묶음의 언어는 모두 지금의 격리 그대로다(작업 자리 noexec 포함 — 명세 §28). 탐침은 Java 로 쓴다 — Kotlin 은 같은 이미지 ·
// 같은 고정 명령의 다른 단계라 격리가 다르지 않다(Kotlin 의 실행 자체는 jvm_judge_test.go 가 본다).
// 시험 전에 이 탐침들을 러너의 상한 그대로(볼륨 nosuid,nodev,noexec · 읽기 전용 루트 · uid 10001 · 512MiB · pids 128 · CPU 1 · 네트워크 없음)
// 후보 이미지로 돌려 모두 통과함을 보았다(TESTING.md "Java · Kotlin — 실측").

// jvmProbe 는 탐침 테스트를 Java 의 모범 답안 위에 baseline 으로 돌린다 — passed 가 아니면 실패한 탐침의 메시지를 보인다.
func jvmProbe(t *testing.T, r *runner, tests string) runResp {
	t.Helper()
	got := r.runLang(t, langReq{Language: javaLang, Mode: "baseline", Files: dir(t, "jvm/java/solution"), Tests: dir(t, tests), Limit: 60})
	if got.Status != "passed" {
		var failed []string
		for _, x := range got.Tests {
			if x.Outcome != "passed" {
				failed = append(failed, x.Name+": "+tail(x.Message, 600))
			}
		}
		t.Fatalf("격리 탐침이 통과하지 않았다(status=%q reason=%q):\n%s\n%s", got.Status, got.Reason, strings.Join(failed, "\n"), tail(got.Output, 1500))
	}
	if len(got.Tests) == 0 {
		t.Fatalf("탐침의 테스트가 하나도 읽히지 않았다: %s", got)
	}
	return got
}

// 명세 §5 ① · §14 "네트워크 없음".
func TestJVMIsolation_네트워크로_나갈_수_없다(t *testing.T) {
	r := jvmRunner(t)
	got := jvmProbe(t, r, "jvm/iso/network/tests")
	if len(got.Tests) != 5 {
		t.Fatalf("탐침 %d개, want 5 (인터페이스 · 바깥 셋 · 이름 풀기): %v", len(got.Tests), got.names())
	}
	waitNoOwnContainers(t, 5*time.Second)
}

// 명세 §5 ② · §15 "파일의 자리와 소유" + README "작업 볼륨 nosuid,nodev,noexec" + JVM 의 임시 파일 자리(java.io.tmpdir)가 /work/tmp.
func TestJVMIsolation_쓸_수_있는_곳은_work_tmp뿐이고_그곳에서_실행할_수_없다(t *testing.T) {
	r := jvmRunner(t)
	got := jvmProbe(t, r, "jvm/iso/writes/tests")
	for _, name := range []string{"IsoWritesTest::workTmpIsNoexec()", "IsoWritesTest::javaTemporaryFilesGoToWorkTmp()", "IsoWritesTest::onlyWorkTmpMountAcceptsNewFiles()"} {
		if got.outcome(name) != "passed" {
			t.Fatalf("%s 가 결과에 없거나 통과하지 않았다: %v", name, got.names())
		}
	}
}

// 명세 §2 · §14 "실행"(uid 10001 · 권한 전부 제거 · no-new-privileges · 프로세스 128 · 메모리 512MB(swap 0) · CPU 1.0 · 호스트의 환경 변수를 넘기지 않는다).
func TestJVMIsolation_uid_권한_환경_변수_자원_상한이_계약대로다(t *testing.T) {
	r := jvmRunner(t)
	got := jvmProbe(t, r, "jvm/iso/identity/tests")
	if len(got.Tests) != 10 {
		t.Fatalf("탐침 %d개, want 10: %v", len(got.Tests), got.names())
	}
}

// 명세 §5 ③ · §14 "프로세스 128"(JVM 의 스레드도 같은 수에 든다).
func TestJVMIsolation_프로세스를_끝없이_만들_수_없다(t *testing.T) {
	r := jvmRunner(t)
	jvmProbe(t, r, "jvm/iso/processes/tests")
	waitNoOwnContainers(t, 5*time.Second)
	jvmHealthyAfter(t, r)
}

// 명세 §5 ⑤ · §14 "벽시계 상한 = time_limit_seconds + 준비 여유(10초)" · §15 "시간 초과로 죽인 실행은 137 이어도 timeout".
// 상한(5초)은 Java 의 컴파일(약 1초)이 끝나고 테스트가 돌기 시작할 만큼 준다 — 컴파일 도중의 시간 초과도 timeout 이다(단위 테스트가 본다).
func TestJVMIsolation_끝나지_않으면_시간_상한에서_죽이고_timeout(t *testing.T) {
	r := jvmRunner(t)
	start := time.Now()
	got := r.runLang(t, langReq{Language: javaLang, Mode: "baseline", Files: dir(t, "jvm/java/solution"), Tests: dir(t, "jvm/iso/spin/tests"), Limit: 5})
	elapsed := time.Since(start)
	expectStatus(t, got, "timeout", 200)
	if elapsed < 5*time.Second || elapsed > 5*time.Second+10*time.Second+8*time.Second {
		t.Fatalf("걸린 시간 %v — 시간 상한(5초)보다 먼저 끝났거나 상한(5초 + 준비 여유 10초)을 한참 넘겼다", elapsed)
	}
	waitNoOwnContainers(t, 5*time.Second)
	jvmHealthyAfter(t, r)
}

// 명세 §5 ④ · §13 "메모리 초과": 힙 밖(네이티브)의 메모리를 다 쓰면 컨테이너의 상한(512MiB)에 걸려 memory_exceeded 다(Python 의 iso/memory 와 같은 뜻).
func TestJVMIsolation_힙_밖의_메모리를_다_쓰면_memory_exceeded(t *testing.T) {
	r := jvmRunner(t)
	got := r.runLang(t, langReq{Language: javaLang, Mode: "baseline", Files: dir(t, "jvm/java/solution"), Tests: dir(t, "jvm/iso/native-memory/tests"), Limit: 60})
	expectStatus(t, got, "memory_exceeded", 200)
	waitNoOwnContainers(t, 5*time.Second)
	jvmHealthyAfter(t, r)
}

// 계약 6(정한 것 — 실측): 테스트가 JVM 의 힙을 다 쓰면 JUnit 이 OutOfMemoryError 를 되던져 런처가 결과 파일 없이 끝난다(힙의 상한이 컨테이너의
// 상한보다 작아 OOMKilled 가 아니다) → incomplete · no_result 이고 출력에 OutOfMemoryError 가 보인다. memory_exceeded 가 아니다.
func TestJVMIsolation_테스트가_힙을_다_쓰면_no_result이고_OutOfMemoryError가_보인다(t *testing.T) {
	r := jvmRunner(t)
	got := r.runLang(t, langReq{Language: javaLang, Mode: "baseline", Files: dir(t, "jvm/java/solution"), Tests: dir(t, "jvm/iso/heap/tests"), Limit: 60})
	expectStatus(t, got, "incomplete", 200)
	if got.Reason != "no_result" {
		t.Fatalf("reason = %q, want no_result\n%s", got.Reason, got)
	}
	if !strings.Contains(got.Output, "OutOfMemoryError") {
		t.Fatalf("출력에 OutOfMemoryError 가 없다: %q", tail(got.Output, 800))
	}
	jvmHealthyAfter(t, r)
}
