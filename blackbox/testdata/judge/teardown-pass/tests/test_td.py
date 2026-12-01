"""본문은 통과하고 fixture 의 정리(teardown)만 실패한다 — pytest 는 같은 이름의 항목을 하나 더 쓴다(failed on teardown)."""
import pytest


@pytest.fixture
def broken_teardown():
    yield 1
    raise RuntimeError("teardown broke")


def test_plain():
    pass


def test_body_ok(broken_teardown):
    assert broken_teardown == 1
