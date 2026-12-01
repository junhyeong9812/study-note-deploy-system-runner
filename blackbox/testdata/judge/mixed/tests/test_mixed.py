import pytest


def test_pass():
    pass


def test_fail():
    # 메시지가 아주 길다 — 응답의 메시지는 잘려야 한다.
    assert False, "M" * 100_000


@pytest.fixture
def broken():
    raise RuntimeError("fixture broke")


def test_error(broken):
    pass
