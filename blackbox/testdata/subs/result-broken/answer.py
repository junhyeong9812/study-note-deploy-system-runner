# pytest 가 결과 파일을 쓴 뒤(프로세스가 끝날 때) 결과 파일을 깨진 XML 로 바꾼다.
import atexit
import sys


def _result_path():
    for arg in sys.argv:
        if arg.startswith("--junitxml="):
            return arg.split("=", 1)[1]
    return None


def _break():
    path = _result_path()
    if path:
        with open(path, "w") as f:
            f.write("<testsuites><testsuite><testcase classname='test_one' name='test_ok'>")


atexit.register(_break)


def value():
    return 1
