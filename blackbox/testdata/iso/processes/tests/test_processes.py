"""탐침 — 프로세스를 끝없이 만들 수 없어야 통과한다(명세 §14 "프로세스 128")."""

import os
import signal
import time


def test_process_count_is_capped():
    children = []
    try:
        for _ in range(400):
            pid = os.fork()
            if pid == 0:
                time.sleep(30)
                os._exit(0)
            children.append(pid)
    except OSError:
        pass
    finally:
        for pid in children:
            try:
                os.kill(pid, signal.SIGKILL)
                os.waitpid(pid, 0)
            except OSError:
                pass
    assert len(children) < 128, f"자식 프로세스를 {len(children)}개 만들었다"
