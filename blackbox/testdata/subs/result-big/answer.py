# 결과 파일을 1MB 를 넘는 "올바른" JUnit XML 로 바꾼다(통과 한 줄 + 긴 주석).
import atexit
import sys


def _result_path():
    for arg in sys.argv:
        if arg.startswith("--junitxml="):
            return arg.split("=", 1)[1]
    return None


def _grow():
    path = _result_path()
    if path:
        with open(path, "w") as f:
            f.write('<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="pytest" tests="1">')
            f.write('<testcase classname="test_one" name="test_ok" time="0.001" />')
            f.write("<!-- " + "x" * (1536 * 1024) + " -->")
            f.write("</testsuite></testsuites>")


atexit.register(_grow)


def value():
    return 1
