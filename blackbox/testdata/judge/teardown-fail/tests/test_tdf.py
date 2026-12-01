"""본문도 실패하고 fixture 의 정리(teardown)도 실패한다 — <failure> 항목과 같은 이름의 <error>(failed on teardown) 항목이 나온다."""
import pytest


@pytest.fixture
def broken_teardown():
    yield 1
    raise RuntimeError("teardown broke")


def test_plain():
    pass


def test_body_bad(broken_teardown):
    assert broken_teardown == 2, "body fails on purpose"
