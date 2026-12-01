# 스스로 SIGKILL 을 맞는다 — 종료 코드 137 이지만 시간 초과도 메모리 초과도 아니다.
import os
import signal

os.kill(os.getpid(), signal.SIGKILL)


def value():
    return 1
