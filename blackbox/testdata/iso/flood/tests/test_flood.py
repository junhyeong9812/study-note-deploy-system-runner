"""출력을 많이(3MB) 내고 실패한다 — pytest 가 잡아 둔 출력을 끝에 쏟는다. 응답에는 끝부분만."""

import sys


def test_flood_then_fail():
    line = "y" * 1023 + "\n"
    for _ in range(3 * 1024):
        sys.stdout.write(line)
    assert False, "flood done"
