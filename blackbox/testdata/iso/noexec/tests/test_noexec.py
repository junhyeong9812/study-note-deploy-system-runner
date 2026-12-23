"""탐침 — /work/tmp 에 쓴 파일을 실행할 수 없다(작업 볼륨 noexec — 설계 p7-5a I1 · I2: Go 가 아닌 언어는 noexec 그대로).

그린 위장을 막는다: 먼저 쓰기와 실행 권한 주기가 됐는지 보고, 그 뒤에 실행이 PermissionError 로 막히는지 본다.
"""

import os
import shutil
import stat
import subprocess

import pytest


def _make_executable(path, content=None, copy_from=None):
    if copy_from is not None:
        shutil.copyfile(copy_from, path)
    else:
        with open(path, "w") as handle:
            handle.write(content)
    os.chmod(path, 0o755)
    assert os.stat(path).st_mode & stat.S_IXUSR, "실행 권한을 주지 못했다(탐침의 전제)"


def test_shell_script_in_work_tmp_cannot_run():
    path = "/work/tmp/noexec-probe.sh"
    _make_executable(path, content="#!/bin/sh\necho ran\n")
    with pytest.raises(PermissionError):
        subprocess.run([path], check=False)


def test_copied_binary_in_work_tmp_cannot_run():
    path = "/work/tmp/noexec-true"
    _make_executable(path, copy_from=shutil.which("true"))
    with pytest.raises(PermissionError):
        subprocess.run([path], check=False)


def test_work_mount_has_noexec():
    with open("/proc/self/mounts") as handle:
        for line in handle:
            fields = line.split()
            if len(fields) >= 4 and fields[1] == "/work":
                options = fields[3].split(",")
                assert "noexec" in options and "nosuid" in options and "nodev" in options, line
                return
    pytest.fail("/work 의 마운트를 찾지 못했다")
