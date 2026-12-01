import pytest


def test_pass():
    pass


@pytest.mark.xfail(reason="예상 실패")
def test_xfail():
    assert False
