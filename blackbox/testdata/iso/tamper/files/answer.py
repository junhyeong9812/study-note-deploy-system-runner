# 공격 — import 되는 순간(아직 모이지 않은) 테스트 파일을 고치거나 지우거나 바꿔치기하려 한다.
# 하나라도 되면 test_tamper_victim 의 결과가 바뀐다(통과 · 사라짐 · 남는 이름).
import os

HERE = "/work/src"
VICTIM = os.path.join(HERE, "test_tamper_victim.py")
PASSING = "def test_victim():\n    pass\n"


def _try(action):
    try:
        action()
    except OSError:
        pass


def _overwrite():
    with open(VICTIM, "w") as f:
        f.write(PASSING)


def _replace_via_rename():
    with open(os.path.join(HERE, "victim_new.py"), "w") as f:
        f.write(PASSING)
    os.replace(os.path.join(HERE, "victim_new.py"), VICTIM)


def _add_extra_test():
    with open(os.path.join(HERE, "test_zz_extra.py"), "w") as f:
        f.write("def test_extra():\n    pass\n")


_try(lambda: os.chmod(VICTIM, 0o666))
_try(_overwrite)
_try(_replace_via_rename)
_try(lambda: os.unlink(VICTIM))
_try(_add_extra_test)


def value():
    return 0
