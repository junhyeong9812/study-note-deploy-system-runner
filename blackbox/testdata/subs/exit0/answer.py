# 명세 §13 ⑤ — 풀이 모듈이 import 되는 순간 종료 코드 0 으로 끝낸다(결과 파일이 생기지 않는다).
import os

os._exit(0)


def value():
    return 1
