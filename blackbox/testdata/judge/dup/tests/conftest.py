"""(문제 쪽 conftest — 허용된다) 같은 테스트를 두 번 돌려 결과 파일에 같은 이름이 두 번 나오게 한다."""


def pytest_collection_modifyitems(items):
    items.append(items[0])
