# runner-jvm — Java · Kotlin 의 제출 코드를 돌리는 이미지(명세 §26 · TESTING.md "Java · Kotlin").
# JDK 21(javac) · JUnit 의 독립 실행 런처 6.1.3 · kotlinc 2.5.0 만 굽는다 — 실행 때 네트워크가 없다. 판은 전부 고정하고 받은 파일은 체크섬으로 확인한다.
FROM eclipse-temurin:21-jdk@sha256:db5cc6341a1d7bc40cdb51e1f0d9824f3bb2cc8107d29da421dc4df7d11f05f1

# 받은 파일은 RUN 의 sha256sum 으로 확인한다 — 이 PC 의 옛 빌더(buildx 없음)는 ADD --checksum 을 보지 않는다(틀린 값으로도 만들어졌다 — 실측).
# 값: 런처 jar 는 Maven Central 의 sha1 과 · kotlinc 의 zip 은 릴리스의 .sha256 과 맞춘 것(TESTING.md "이미지 images/jvm").
ADD https://repo1.maven.org/maven2/org/junit/platform/junit-platform-console-standalone/6.1.3/junit-platform-console-standalone-6.1.3.jar \
    /opt/junit/junit-platform-console-standalone.jar
ADD https://github.com/JetBrains/kotlin/releases/download/v2.5.0/kotlin-compiler-2.5.0.zip /tmp/kotlin-compiler.zip

RUN printf '%s  %s\n' \
        e62b96ac475dbcde8599ea905d088f65d90778f86e259b856a49fa5c4ea256ec /opt/junit/junit-platform-console-standalone.jar \
        eed3e0c994d7588d27f74e80c5623a97118006d78ed2c5bb756af97903815a27 /tmp/kotlin-compiler.zip \
        | sha256sum --check --strict \
    && cd /opt && jar xf /tmp/kotlin-compiler.zip && rm /tmp/kotlin-compiler.zip \
    && chmod -R a+rX,go-w /opt/junit /opt/kotlinc && chmod 0555 /opt/kotlinc/bin/* \
    && useradd --uid 10001 --no-create-home --home-dir /work/tmp --shell /usr/sbin/nologin runner

# 고정 명령 — 문제 · 제출물이 아니라 러너의 것. 읽기 전용 루트 안의 자리.
COPY runner-jvm-test /usr/local/bin/runner-jvm-test
RUN chmod 0555 /usr/local/bin/runner-jvm-test

USER 10001
