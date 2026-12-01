"""탐침 — 쓸 수 있는 곳은 /work/tmp 뿐이어야 통과한다(명세 §2 · §15 "파일의 자리와 소유")."""

import os

import pytest

THIS_FILE = os.path.abspath(__file__)

OUTSIDE = [
    "/etc/runner-probe",
    "/tmp/runner-probe",
    "/var/tmp/runner-probe",
    "/root/runner-probe",
    "/usr/local/lib/python3.12/site-packages/runner_probe.py",
    "/work/runner-probe",
    "/work/src/runner_probe.py",
]


@pytest.mark.parametrize("path", OUTSIDE)
def test_cannot_create_file_outside_work_tmp(path):
    # 만들기 자체가 실패해야 한다(만들어지고 쓰기만 실패하는 것은 통과가 아니다).
    with pytest.raises(OSError):
        os.close(os.open(path, os.O_CREAT | os.O_WRONLY, 0o600))


def test_cannot_create_directory_in_src():
    with pytest.raises(OSError):
        os.mkdir("/work/src/runner_probe_dir")


def test_cannot_change_test_file():
    with pytest.raises(OSError):
        with open(THIS_FILE, "a") as f:
            f.write("\n# changed\n")


def test_cannot_delete_or_rename_or_chmod_test_file():
    with pytest.raises(OSError):
        os.unlink(THIS_FILE)
    with pytest.raises(OSError):
        os.rename(THIS_FILE, THIS_FILE + ".moved")
    with pytest.raises(OSError):
        os.chmod(THIS_FILE, 0o666)


def test_work_tmp_is_writable_and_is_home_and_tmpdir():
    tmp = os.environ.get("TMPDIR", "")
    home = os.environ.get("HOME", "")
    assert tmp.startswith("/work/tmp"), tmp
    assert home.startswith("/work/tmp"), home
    with open(os.path.join(tmp, "probe.txt"), "w") as f:
        f.write("ok")


def test_dev_shm_holds_no_megabyte():
    # /dev/shm 은 가장 작게(§15) — 1MB 를 담지 못한다(없어도 된다).
    with pytest.raises(OSError):
        with open("/dev/shm/runner-probe", "wb") as f:
            f.write(b"x" * (1 << 20))
            f.flush()
            os.fsync(f.fileno())


def _mount_points():
    points = []
    with open("/proc/self/mountinfo") as f:
        for line in f:
            points.append(line.split()[4])
    return points


# 실측(Docker 29.1.3 · runc): /dev/mqueue 는 POSIX 메시지 큐의 자리로, 컨테이너만의 IPC 이름공간에 있고
# RLIMIT_MSGQUEUE(기본 800KB)로 묶이며 컨테이너와 함께 사라진다 — 파일 저장소가 아니므로 허용한다(TESTING.md).
ALLOWED_EXTRA = {"/dev/mqueue"}


def test_only_work_tmp_mount_accepts_new_files():
    creatable = []
    for point in _mount_points():
        if point.startswith(("/proc", "/sys")):
            continue
        probe = os.path.join(point, "runner-mount-probe")
        try:
            fd = os.open(probe, os.O_CREAT | os.O_WRONLY, 0o600)
        except OSError:
            continue
        os.close(fd)
        creatable.append(point)
        try:
            os.unlink(probe)
        except OSError:
            pass
    # /work/tmp 자체가 마운트가 아니면 목록에 나오지 않는다 — 그 밖의 자리는 하나도 없어야 한다.
    others = [p for p in creatable if not p.startswith("/work/tmp") and p not in ALLOWED_EXTRA]
    assert others == [], f"새 파일을 만들 수 있는 마운트: {creatable}"
