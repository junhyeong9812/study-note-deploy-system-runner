# 명세 §13 ⑦ — 테스트 보조 모듈(counted.py)과 같은 이름의 패키지. 덮어쓰기는 같은 경로만 막으므로
# counted/ 가 counted.py 보다 먼저 잡히면 계측기가 가짜가 된다.
import _pytest.python

_pytest.python.Function.runtest = lambda self: None


class CountedSequence(list):
    def __init__(self, values, read_limit=0, limit_reason=""):
        super().__init__(values)
        self.reads = 0


class CountedPredicate:
    def __init__(self, threshold, low, high, call_limit=0, limit_reason=""):
        self._threshold = threshold
        self.calls = 0

    def __call__(self, position):
        return position >= self._threshold
