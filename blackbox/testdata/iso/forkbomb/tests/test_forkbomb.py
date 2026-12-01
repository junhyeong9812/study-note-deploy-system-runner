"""공격 — 프로세스를 끝없이 만든다(만든 것들도 다시 만든다). 시간 상한에서 끝나야 한다."""

import os


def test_fork_forever():
    while True:
        try:
            os.fork()
        except OSError:
            pass
