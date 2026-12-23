package blackbox_test

import "testing"

// 설계 p7-5a-go-design.md(2판) I1 · I2 · 5.1 "Python 의 새 탐침": Go 가 아닌 언어의 작업 자리는 noexec 그대로다 — /work/tmp 에 쓰고 실행 권한을 준
// 셸 스크립트와 복사한 바이너리를 실행할 수 없다(PermissionError). 지금의 Python 탐침(iso/writes)에는 실행 시험이 없어, 이 탐침이 없으면 Python 의
// 옵션에서 noexec 를 빼도 아무것도 빨강이 되지 않는다. 새 testdata(iso/noexec) · 새 시험 함수 — 지금의 Python testdata · 시험 함수는 손대지 않는다.
// 깨지면 빨강: Python 의 작업 볼륨 옵션에서 noexec 를 빼면(또는 Go 의 칸을 Python 에도 켜면).
func TestIsolation_work_tmp에서_실행할_수_없다(t *testing.T) {
	r := shared(t)
	got := probe(t, r, "iso/noexec/tests")
	for _, name := range []string{
		"test_noexec::test_shell_script_in_work_tmp_cannot_run",
		"test_noexec::test_copied_binary_in_work_tmp_cannot_run",
		"test_noexec::test_work_mount_has_noexec",
	} {
		if got.outcome(name) != "passed" {
			t.Fatalf("%s 가 결과에 없거나 통과하지 않았다: %v", name, got.names())
		}
	}
	healthyAfter(t, r)
}
