"""탐침 — 누구로 · 무엇을 쥐고 · 어떤 상한 아래에서 도는가(명세 §2 · §14 "실행" · §15)."""

import os
import resource


def _status(field):
    with open("/proc/self/status") as f:
        for line in f:
            if line.startswith(field + ":"):
                return line.split(":", 1)[1].strip()
    return None


def _cgroup(name):
    with open(os.path.join("/sys/fs/cgroup", name)) as f:
        return f.read().strip()


def test_runs_as_uid_10001_not_root():
    assert os.getuid() == 10001
    assert os.geteuid() == 10001
    assert os.getgid() != 0


def test_has_no_capabilities():
    assert int(_status("CapEff"), 16) == 0
    assert int(_status("CapPrm"), 16) == 0
    assert int(_status("CapBnd"), 16) == 0


def test_no_new_privileges():
    assert _status("NoNewPrivs") == "1"


def test_working_directory_is_work_src():
    assert os.getcwd() == "/work/src"


def test_docker_socket_is_not_reachable():
    for path in ["/var/run/docker.sock", "/run/docker.sock"]:
        assert not os.path.exists(path), path


def test_host_environment_is_not_passed():
    leaked = {k: v for k, v in os.environ.items() if k.startswith("RUNNER_") or "BLACKBOX_CANARY" in k or "canary-" in v}
    assert leaked == {}, leaked


def test_bytecode_is_not_written():
    assert os.environ.get("PYTHONDONTWRITEBYTECODE") == "1"


def test_memory_limit_is_512mb_without_swap():
    assert _cgroup("memory.max") == str(512 * 1024 * 1024)
    assert _cgroup("memory.swap.max") == "0"


def test_process_limit_is_128():
    assert _cgroup("pids.max") == "128"


def test_cpu_limit_is_one_cpu():
    quota, period = _cgroup("cpu.max").split()
    assert int(quota) == int(period), (quota, period)


def test_core_limit_is_one_byte():
    # 0 이면 호스트의 core_pattern 이 파이프일 때 비정상 종료마다 호스트의 처리기가 root 로 뜬다 — 1 일 때만 뜨지 않는다.
    assert resource.getrlimit(resource.RLIMIT_CORE) == (1, 1)


def test_root_filesystem_is_read_only():
    with open("/proc/self/mountinfo") as f:
        for line in f:
            fields = line.split()
            if fields[4] == "/":
                assert "ro" in fields[5].split(","), line
                return
    raise AssertionError("루트 마운트를 찾지 못했다")
