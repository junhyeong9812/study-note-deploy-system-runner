# runner-rust — Rust 의 제출 코드를 돌리는 이미지(명세 §26 · 설계 p7-5c 2.2 · TESTING.md "Rust").
# Rust 1.100.1 만 쓴다 — 실행 때 네트워크가 없다(외부 crate 없음 · 표준 라이브러리는 이미 컴파일된 채로 온다 — Go 처럼 구울 캐시가 없다).
# 판은 digest 로 고정한다. 이 digest 는 다중 아키텍처 목록(OCI image index)의 것이다 — 이미지를 만드는 서버의 아키텍처에 맞는 판이 받아진다.
FROM rust:1.100.1-slim-bookworm@sha256:47145dcd375f5f2a29b245a79009b5a341c6001cf42e9bff5f5e5ab9f4abf16a

# /opt/rust = 도구 폴더(cargo · rustc)의 링크. 언어 설정의 PATH 가 이것을 맨 앞에 둬 rustup 의 대리 명령을 거치지 않는다 —
# rust-toolchain.toml 이 힘을 갖지 못한다(실측).
RUN useradd --uid 10001 --no-create-home --home-dir /work/tmp --shell /usr/sbin/nologin runner \
    && ln -s "$(dirname "$(dirname "$(rustup which cargo)")")" /opt/rust \
    && /opt/rust/bin/cargo --version && /opt/rust/bin/rustc --version

# cargo 의 설정(CARGO_HOME — 언어 설정이 가리킨다) · 고정 명령 둘 — 문제 · 제출물이 아니라 러너의 것. 읽기 전용 루트 안의 자리.
COPY cargo-config.toml /opt/cargo-home/config.toml
COPY runner-rust-test runner-rust-each /usr/local/bin/
RUN chmod 0444 /opt/cargo-home/config.toml && chmod 0555 /usr/local/bin/runner-rust-test /usr/local/bin/runner-rust-each

USER 10001
