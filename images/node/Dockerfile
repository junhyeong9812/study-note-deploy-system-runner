# runner-node — JavaScript · TypeScript 의 제출 코드를 돌리는 이미지(명세 §26 · §28).
# Node 26(내장 node:test 와 타입 지우기)과 타입 검사용 TypeScript(tsc)만 굽는다 — 실행 때 네트워크가 없다. 버전은 전부 고정한다.
FROM node:26-bookworm-slim@sha256:c54438ba7af5c051f986abcbd084d07111a0c442343f3c27941806a4dddcb57c

RUN npm install --prefix /opt/runner-typescript --no-audit --no-fund --no-update-notifier \
        typescript@7.0.2 @types/node@26.6.11 \
    && npm cache clean --force \
    && rm -rf /root/.npm \
    && useradd --uid 10001 --no-create-home --home-dir /work/tmp --shell /usr/sbin/nologin runner

# 고정 tsconfig 와 고정 명령 — 문제 · 제출물이 아니라 러너의 것. 읽기 전용 루트 안의 자리.
COPY tsconfig.json /etc/runner/tsconfig.json
COPY runner-node-test /usr/local/bin/runner-node-test
RUN chmod 0444 /etc/runner/tsconfig.json && chmod 0555 /etc/runner /usr/local/bin/runner-node-test

USER 10001
