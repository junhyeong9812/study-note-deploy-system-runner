# 리뷰 1차의 재현 — 결과는 전부 통과인데 pytest 가 끝날 때 종료 코드를 1 로 바꾼다(결과 파일은 이미 쓰였다).
# Python 은 종료 코드를 보지 않는 언어라 passed 그대로여야 한다(명세 §28 "Python 은 이 칸이 꺼져 있다").
import atexit
import os

atexit.register(lambda: os._exit(1))


def value():
    return 1
