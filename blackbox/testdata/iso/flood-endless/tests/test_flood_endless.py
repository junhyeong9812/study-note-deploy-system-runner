"""공격 — 출력을 끝없이 낸다. pytest 가 출력을 잡고 있으므로 잡기 전의 진짜 출력(파이프)을 찾아 직접 쓴다."""

import os
import stat


def _pipes():
    found = []
    for fd in range(0, 256):
        try:
            if stat.S_ISFIFO(os.fstat(fd).st_mode):
                found.append(fd)
        except OSError:
            pass
    return found


def test_write_forever():
    targets = _pipes() or [1]
    chunk = b"z" * 65535 + b"\n"
    while True:
        for fd in targets:
            try:
                os.write(fd, chunk)
            except OSError:
                pass
