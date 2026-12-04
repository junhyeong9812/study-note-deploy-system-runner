# 러너 자신의 이미지(제출 코드를 돌리는 이미지는 images/python).
# 외부 모듈 0 — go.sum 이 없다.
FROM golang:1.23-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /runner ./cmd/runner

# 단위 테스트 단계 — `docker build --target test .`(블랙박스 테스트는 실제 Docker 가 필요해 여기서 돌리지 않는다).
# cmd/runner 의 테스트는 compose 의 stop_grace_period 를 읽는다 — 이 단계에만 싣는다(실행 이미지는 build 의 실행 파일만 받는다).
FROM build AS test
COPY docker-compose.yml ./
RUN go vet ./... && go test ./internal/... ./cmd/...

FROM alpine:3.20
# 비root 로 돈다. Docker 소켓은 root:docker(0660)이므로 소켓의 그룹을 compose 의 group_add 로 받는다(README "띄우기").
RUN adduser -D -H -u 10100 runner && mkdir -p /var/lib/study-note-runner && chown runner /var/lib/study-note-runner
COPY --from=build /runner /usr/local/bin/runner
USER 10100
ENTRYPOINT ["runner"]
