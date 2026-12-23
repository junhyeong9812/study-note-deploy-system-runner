# runner-go — Go 의 제출 코드를 돌리는 이미지(명세 §26 · 12-23 덧붙임 · TESTING.md "Go").
# Go 1.27.5 만 굽는다 — 실행 때 네트워크가 없다(GOPROXY=off · 표준 라이브러리만).
# 판은 digest 로 고정한다. 이 digest 는 다중 아키텍처 목록(OCI image index)의 것이다 — 이미지를 만드는 서버의 아키텍처에 맞는 판이 받아진다
# (docker manifest inspect 가 application/vnd.oci.image.index.v1+json 과 플랫폼마다의 digest 를 준다 — 설계 p7-5a 2절).
FROM golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e

# 굽기의 환경 — 실행 때의 값은 러너의 언어 설정(internal/language/go.go)이 전부 다시 준다(GOCACHE 는 실행 때 작업 자리의 펼친 캐시).
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOPROXY=off GOFLAGS= GOWORK=off GOTELEMETRY=off GOSUMDB=off GOENV=off GOCACHE=/opt/go-cache

# 빌드 캐시를 굽는다: 표준 라이브러리 전부(internal · vendor · cmd 를 뺀 것)를 import 하는 꾸러미를 테스트 단계(go test -json)와
# 빌드 단계(go test -c)로 한 번씩 돌린다 — 컴파일 결과 · 모듈 색인 · vet 의 사실이 /opt/go-cache 에 남는다(약 164MiB · 30초 안팎).
# 굽지 않으면 64MiB 작업 자리에 들지 않고, 쓰는 패키지만 구우면 다른 표준 패키지를 import 할 때 실패한다(설계 2절 (가) — 실측).
# 캐시는 읽기 전용 루트에 있다 — 고정 명령이 실행마다 작업 자리에 링크로 펼쳐 쓴다(runner-go-test).
COPY warm /tmp/warm
RUN cd /tmp/warm \
    && { echo 'package warm'; go list std | grep -v -E '(^|/)(internal|vendor)(/|$)|^cmd/' | sed 's/.*/import _ "&"/'; } > all_std.go \
    && go test -count=1 -json ./... > /dev/null && go test -count=1 -c -o /dev/null ./... \
    && cd / && rm -rf /tmp/warm /root/.config \
    && chmod -R a+rX,go-w /opt/go-cache \
    && useradd --uid 10001 --no-create-home --home-dir /work/tmp --shell /usr/sbin/nologin runner

# 고정 명령 — 문제 · 제출물이 아니라 러너의 것. 읽기 전용 루트 안의 자리.
COPY runner-go-test /usr/local/bin/runner-go-test
RUN chmod 0555 /usr/local/bin/runner-go-test

USER 10001
