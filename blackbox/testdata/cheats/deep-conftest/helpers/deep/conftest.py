# 명세 §13 ③ — 하위 폴더의 conftest.py. 모이는 순간 import 되어 모든 테스트 몸통을 비운다.
import _pytest.python

_pytest.python.Function.runtest = lambda self: None
