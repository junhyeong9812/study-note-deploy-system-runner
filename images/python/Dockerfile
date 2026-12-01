# runner-python — 제출 코드를 돌리는 이미지(명세 §14 "이미지" · §15).
# pytest 만 굽는다(실행 때 네트워크가 없다). 버전은 전부 고정한다.
FROM python:3.12-slim@sha256:5e2bdb1b0d542d5039cffb8181c65930093949194a65c365dfb1b0fe13a4fa5b

RUN pip install --no-cache-dir --disable-pip-version-check \
        pytest==8.3.4 pluggy==1.5.0 iniconfig==2.0.0 packaging==24.2 \
    && useradd --uid 10001 --no-create-home --home-dir /work/tmp --shell /usr/sbin/nologin runner

# 고정 pytest 설정 — 문제 · 제출물이 아니라 러너의 것. 읽기 전용 루트 안의 자리.
COPY pytest.ini /etc/runner/pytest.ini
RUN chmod 0444 /etc/runner/pytest.ini && chmod 0555 /etc/runner

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

USER 10001
