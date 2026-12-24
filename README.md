# runner — 제출한 코드를 격리 컨테이너에서 준비된 테스트로 돌린다

backend 가 보낸 제출물(폴더 · 파일)과 문제의 테스트를 **제출마다 새 컨테이너**에 넣고, 요청의 언어(`python` · `javascript` · `typescript` · `java` · `kotlin` · `go` · `rust`)의 고정 명령(pytest · `node --test` · `javac`/`kotlinc` + JUnit 의 독립 실행 런처 · `go test` · `cargo test`)으로 돌려 결과 파일(JUnit XML · Go 는 `go test -json` 의 이벤트 줄 · Rust 는 테스트마다 한 줄)로 판정한다. 컨테이너는 네트워크 · 비밀값 · 쓸 수 있는 루트 · root · 권한이 없고, CPU · 메모리 · 프로세스 · 시간 · 출력에 상한이 있다. 끝나면(시간 초과 · 요청이 끊김 포함) 컨테이너와 그 파일을 지운 뒤에 답한다.

Go 표준 라이브러리만 쓴다(외부 모듈 0). Docker 엔진은 유닉스 소켓 위의 HTTP 로 직접 부른다.

## 길과 응답

| 길 | 머리글 | 하는 일 |
|---|---|---|
| `POST /runs` | `X-Runner-Secret` | 제출 하나를 돌려 판정한다. 비밀값이 틀리면 몸을 읽기 전에 401 |
| `GET /health` | 없음 | 200 `{"status":"ok","running":0,"runtime":"runc","engine_reachable":true,"image_present":true,"images":{"python":true},"leaked_containers":0,"own_containers":0}` — `images` 는 켠 언어마다 이미지가 있는가 · `image_present` 는 그 모두가 있을 때만 참. 엔진에 닿지 못하거나 켠 언어의 이미지가 하나라도 없으면 **503** `"status":"degraded"`(아래 "운영에서 볼 것") |
| `GET /usage` | `X-Runner-Settings-Secret` | 오늘 · 최근 한 시간의 실행 수와 결과별 수(제출의 내용은 없다) |

요청 `POST /runs`:

```json
{"mode": "baseline|judge", "language": "python|javascript|typescript|java|kotlin|go|rust", "time_limit_seconds": 60,
 "files": [{"path": "lru/cache.py", "content_base64": "…"}],
 "tests": [{"path": "test_lru_cache.py", "content_base64": "…"}],
 "expected_tests": ["test_lru_cache::test_get"]}
```

- `tests` 의 경로는 문제의 `tests/` **안에서의** 상대 경로이고 실행 폴더의 루트에 놓인다. 같은 경로의 제출 파일은 테스트의 것으로 덮인다(`overwritten_paths`).
- `baseline` 은 `expected_tests` 없이 돌리고(칸이 있으면 `null` 이어도 422 `bad_expected_tests`), 응답의 `tests[].name` 이 그 문제의 기대 목록이 된다. `judge` 는 `expected_tests` 가 필수다.
- `language` 는 언어 설정 한 덩어리(이미지 · 고정 명령 · 환경 변수 · 결과를 읽는 법 · 거절 규칙 · 알림 글 — `internal/language`)를 고른다. 러너가 모르는 이름이거나 켜지 않은 언어(`RUNNER_LANGUAGES` 밖)면 422 `bad_language`.
- 모르는 칸은 받지 않는다(422 `unknown_field`) — 요청의 글이 이미지 · 명령 · 마운트 · 런타임 · 상한을 고르지 못한다.

응답(차례대로 먼저 걸리는 것):

| HTTP | `status` | 경우 |
|---|---|---|
| 401 | `unauthorized` | 비밀값 없음 · 틀림 |
| 413 | `too_large` | 몸 > 4MiB(다 읽지 않는다) |
| 400 | `invalid_input` + `reason: bad_body` | 몸을 다 받지 못했다(`Content-Length` 보다 적게 오고 끊김) |
| 422 | `invalid_input` + `reason` | 입력의 검사(파일 200개 · 하나 256KiB · 합 2MiB · 경로의 꼴 · 깊이 32 · 겹침 · 대소문자 · UTF-8 · base64 · `time_limit_seconds` 1~300 · `expected_tests` 1~2,000개 · JSON · 모르는 칸 · 모르거나 켜지 않은 언어 `bad_language`) |
| 422 | `rejected` + `rejected_paths` | 테스트 도구를 가리는 제출 파일(아래) |
| 429 | `busy` | 이미 하나가 돈다 — 기다리게 하지 않는다 |
| 429 | `limit_reached` | 오늘의 실행 수가 `RUNNER_DAILY_LIMIT` 에 닿았다 |
| 503 | `runner_error` | 요청한 언어의 이미지 없음(`image_missing` — 받아 오지 않는다 · 다른 언어의 이미지는 보지 않는다) · 엔진 오류(`engine_error` — 엔진의 응답을 잃음 · exec 의 출력이 틀 중간에서 끊김 포함) · 하루 수의 기록 실패(`state_error`) · 러너가 내려가는 중(SIGTERM)이라 멈춘 실행(`shutting_down`) |
| 200 | `timeout` | 벽시계 `time_limit_seconds` + 10초를 넘겨 죽였다(종료 코드가 137 이어도 · 테스트가 끝난 뒤 결과를 꺼내다 기한이 지나도). 마감은 **실행의 시작**(러너가 실행에 든 때)부터 잰다 — 볼륨 · 컨테이너 만들기 · 파일 넣기 · 빌드 단계(컴파일) · 테스트가 모두 이 하나의 마감 안이다(언어마다 따로 주는 시간은 없다) |
| 200 | `memory_exceeded` | Docker 의 `OOMKilled`(빌드 도중이어도) |
| 200 | `incomplete` + `reason: build_failed` | 고정 명령의 빌드 단계(TypeScript 의 타입 검사 · Java · Kotlin 의 컴파일 · Go 의 `go test -c`(컴파일 · 링크 · vet — 실행하지 않는다) · Rust 의 `cargo test --no-run`)가 실패했다 — 고정 명령이 남긴 단계 표식이 있고 결과 파일이 없을 때만(출력의 글로 짐작하지 않는다). `output` 에 컴파일러의 글(`TS2322` · `error: incompatible types` · `error: return type mismatch` · Go 의 `syntax error` · vet 의 글 등). JVM 의 컴파일러가 제 힙을 다 써 `OutOfMemoryError` 로 스스로 끝난 것도 여기다(컨테이너의 상한에 걸려 죽은 것은 `memory_exceeded`) |
| 200 | `incomplete` + `reason` | 결과 파일 없음 · 깨짐 · 1MiB 초과 · 일반 파일 아님 · Node 의 실패한 묶음에 테스트가 없음 · Go 의 테스트 없이 실패한 패키지가 하나라도 있음(다른 패키지에 결과가 있어도) · Go 의 끝이 없는 패키지 · Rust 의 끝나지 않은 테스트 파일 · 읽지 못한 줄(`no_result`) · 0개(`no_tests`) · 같은 이름 두 번(`duplicate_tests` — 단 둘 가운데 하나가 pytest 의 fixture 정리 실패 `failed on teardown …` 이면 그 테스트의 한 줄 `error` 로 합친다 → `failed`) · 기대한 이름이 없음(`missing_tests`) · 기대하지 않은 이름(`unexpected_tests`) · 건너뜀 · xfail(`skipped`) |
| 200 | `failed` | 실패 · 오류가 하나라도 |
| 200 | `incomplete` + `reason: tool_failed` | 종료 코드를 보는 언어(`javascript` · `typescript` · `java` · `kotlin` · `go` · `rust`)에서 결과대로면 `passed` 인데 고정 명령의 종료 코드가 0 이 아니다 — node 26 의 JUnit 리포터는 부모 테스트 · `after` 훅의 실패를 결과에 싣지 않는다(종료 코드에만 드러난다). JVM 은 묶음의 실패를 테스트의 `error` 로 싣지만(실측) 결과에 없는 실패를 잡는 그물로 켠다(예: 종료 훅의 `Runtime.halt(3)`). Go 는 패키지 하나라도 실패하면 1 로 끝난다(예: `TestMain` 이 테스트 뒤 `os.Exit(3)` · 결과 파일을 지어 쓰고 부모를 죽임 — 137). Rust 도 같다(테스트 하나라도 실패하면 cargo 가 101 · 목록을 읽지 못한 테스트 파일도). 종료 코드는 `passed` 를 낮추는 데에만 쓴다. Python 은 보지 않는다 |
| 200 | `passed` | 이름이 기대 목록과 정확히 같고(baseline 은 1개 이상) 전부 통과(종료 코드를 보는 언어는 종료 코드 0 까지) |

실행한 요청의 몸: `status` · `reason` · `tests[{name, outcome, message(4KiB 까지), duration_seconds}]` · `output`(표준 출력 + 오류의 끝 64KiB) · `output_truncated` · `duration_seconds` · `overwritten_paths` · `runtime` · `notice`(아래 "통과가 보장하는 범위" — 언어마다). 테스트 이름: Python = JUnit 의 `classname::name`(예: `test_boundaries::test_x[half_open]`) · Node = `<테스트 파일의 경로>::<감싼 describe 들>::<test>`(예: `sub/b.test.mjs::works` · `mathutil.test.ts::clamp::inside` — 경로는 `tests[].path` 와 같은 꼴) · Java · Kotlin = `<최상위 테스트 클래스의 온전한 이름>::<중첩 클래스들>::<테스트 이름>`(예: `MathUtilTest::clampInside()` · `shapes.ShapesTest::Inner::Deeper::works()` · `shapes.ShapesTest::valued(int)[1]` — 런처의 옛 꼴 XML 의 `classname` 을 `$` 로 가르고 `name` 을 괄호 · 매개변수의 타입 · `[번호]` 그대로 붙인다 · `@DisplayName` 은 쓰지 않는다) · Go = `<패키지의 import 경로>::<조각>::<조각>…`(예: `lru::TestCacheEvictsOldest` · `lru::TestCacheGetMovesToNewest::capacity_one` — Go 가 준 테스트 이름을 `/` 로 가르고 조각마다 `\` 를 `\\` 로 · `:` 를 `\:` 로 적어 잇는다: `t.Run("a::b")` 는 `…::a\:\:b`, `t.Run("a", …t.Run("b"))` 는 `…::a::b` — 한 실행 안에서 Go 의 이름이 다르면 러너의 이름도 다르다 · 상위와 하위 테스트를 모두 싣는다) · Rust = `<테스트 파일의 이름>::<모듈>::<함수>`(예: `cache::evicts_oldest` — `tests/cache.rs` 의 함수). 결과 파일의 `<testcase>` 는 어느 깊이에 있어도 읽는다 · Go 의 결과 파일은 끝까지(줄 길이와 상관없이) 패키지마다 읽는다.

언어마다 제 거절 규칙만 건다(한 언어의 규칙은 다른 언어의 요청에 걸리지 않는다 — 예: Python 요청의 `x_test.go` 는 받는다).

**거절하는 제출 파일 — Node(`javascript` · `typescript`)**: node 26 이 저절로 줍는 테스트 파일 — 마지막 조각이 `*.test.*` · `*-test.*` · `*_test.*` · `test-*.*` · `test.*`(확장자와 상관없이 · 대소문자 그대로) 이거나 폴더 조각 하나가 `test` 인 것 · `package.json` · `tsconfig.json`(어느 깊이든 — 빌드 설정은 이미지의 것) · 조각 하나가 `node_modules` 인 경로. 테스트 파일과 같은 경로여도 거절이 먼저다.

**거절하는 제출 파일 — Java · Kotlin(`java` · `kotlin` — 같은 규칙)**: 마지막 조각이 `module-info.java` · `junit-platform.properties`(어느 깊이든) · 조각 하나가 `META-INF`(어느 깊이든 · 대소문자 그대로) · 런처가 테스트 클래스로 줍는 이름의 소스 — 마지막 조각이 `.java` · `.kt` 이고 확장자를 뗀 이름이 `Test` 로 시작하거나 `Test` · `Tests` 로 끝나는 것(JUnit 의 기본 클래스 이름 무늬 · 대소문자 그대로). 테스트 파일과 같은 경로여도 거절이 먼저다(무늬가 아닌 테스트 쪽 도우미와 같은 경로는 덮어쓰기). 파일 이름만 본다 — 파일 안의 클래스 이름은 보지 않는다("통과가 보장하는 범위").

**거절하는 제출 파일 — Go**: 마지막 조각이 `_test.go` 로 끝나는 것(어느 깊이든 · 대소문자 그대로 — 테스트 생성기가 줍는다) · 마지막 조각이 `go.work` · `go.work.sum` · 폴더 조각(마지막 조각을 뺀 것) 하나가 `vendor`(`vendor` 라는 이름의 파일은 받는다) · 마지막 조각이 `go.mod` 이고 테스트 쪽에 같은 경로가 없는 것(하위 `go.mod` 는 따로 된 모듈이라 그 아래가 `./...` 에서 조용히 빠진다 · 문제가 루트 `go.mod` 를 두지 않았으면 제출이 모듈 설정을 정하지 못하게). 앞의 셋은 테스트 파일과 같은 경로여도 거절이 먼저이고, `go.mod` 는 테스트 쪽에 같은 경로가 있으면 문제의 것으로 덮인다(`overwritten_paths`). 받는 것: `go.sum`(의존성이 없어 읽히지 않는다) · `testdata/` · `*.s`(Go 어셈블리 — 테스트 단계에서 Go 코드와 같은 등급) · `*.c` · `*.swig`(`CGO_ENABLED=0` 이라 빌드에서 빠진다) · `_` 로 시작하는 파일. 검사기(study-note 의 `check_notes.py`)가 같은 규칙을 쓴다.

**거절하는 제출 파일 — Rust**: 첫 조각이 `tests` 인 것(cargo 가 저절로 통합 테스트로 줍는다) · 실행 폴더 루트의 `build.rs`(빌드 단계에서 제출 코드가 돈다 — `src/build.rs` 는 평범한 모듈이라 받는다) · 마지막 조각이 `rust-toolchain` · `rust-toolchain.toml` · 마지막 조각이 `Cargo.toml` · `Cargo.lock` 이고 테스트 쪽에 같은 경로가 없는 것(대소문자 그대로). 앞의 셋은 테스트 파일과 같은 경로여도 거절이 먼저이고, 빌드 설정은 테스트 쪽에 같은 경로가 있으면 문제의 것으로 덮인다. `.cargo/` 는 모든 언어에서 경로의 꼴로 막힌다(`.` 으로 시작하는 조각). 받는 것: `src/main.rs` · `src/bin/` · `examples/` · `benches/`(테스트 단계에서 실행되지 않는다). 검사기가 같은 규칙을 쓴다.

**거절하는 제출 파일 — Python**: 마지막 조각이 `conftest.py` · `pytest.ini` · `pyproject.toml` · `tox.ini` · `setup.cfg` · `setup.py` · `pytest.py` · `sitecustomize.py` · `usercustomize.py` · `*.pth` · `*.pyc` · `*.pyo`(어느 깊이든) · `__pycache__/` 아래의 모든 파일(어느 깊이든 — 내용이 UTF-8 이어도) · 최상위 이름이 `pytest` · `_pytest` · Python 3.12 표준 라이브러리 이름 · 테스트 쪽 최상위 이름(경로까지 같으면 덮어쓰기). 최상위 이름은 한 조각이면 `.py` 를 뗀 것, 두 조각 이상이면 첫 폴더.

## 한 실행의 차례

1. tmpfs 를 쓰는 볼륨(`runner-work-…` · 64MiB · root 0755 · `nosuid,nodev,noexec` — **Go 와 Rust 만 `noexec` 가 없다**: `size=64m,mode=0755,uid=0,gid=0,nosuid,nodev`)을 만든다. 옵션은 한 곳(`workVolumeDriverOptions`)에서 만들고 언어 설정의 칸 `RunsWorkspaceExecutables` 하나로만 갈린다. 같은 옵션을 컨테이너의 마운트(`VolumeOptions.DriverConfig`)에도 싣는다 — 엔진이 볼륨을 다시 만들어도(아래 "일부러 단순하게 둔 곳") 같은 옵션의 tmpfs 다.
2. 컨테이너(`runner-run-…`)를 대기 상태(`sleep infinity`)로 띄운다 — 네트워크 none(+`NetworkDisabled`) · 읽기 전용 루트 · uid/gid 10001 · `CapDrop: ALL` · `no-new-privileges` · 프로세스 128 · 메모리 512MiB(swap 0) · CPU 1.0 · 코어 한도 1바이트(0 이 아니다 — 아래 "받아들인 위험") · `IpcMode: none`(/dev/shm 없음) · 로그 256KiB 하나 · 환경 변수는 코드의 고정 목록뿐 · 표지 `runner.owner=study-note-runner` · `runner.created=<유닉스 초>`.
3. 러너가 만든 tar 를 엔진의 archive API 로 `/work` 에 푼다: `/work/src`(제출 위에 테스트를 덮은 것 — root 소유 · 파일 0444 · 폴더 0555)와 `/work/tmp`(uid 10001 · 0700 — `HOME` · `TMPDIR` · 결과 파일). 일반 파일과 폴더만 싣는다(링크 · 특수 파일 없음). 호스트의 경로를 묶지 않는다.
   - `--tmpfs` 마운트에는 archive API 로 넣을 수 없다(숨겨지거나 "읽기 전용 루트"로 거절 — 실측). tmpfs 볼륨은 도는 컨테이너에서만 보이므로 이 차례로 한다.
4. exec 로 언어의 고정 명령(실행 폴더 `/work/src` · uid 10001 · 환경 변수는 언어 설정의 고정 목록뿐). 출력은 끝 64KiB 만 메모리에 둔다.
   - Python: `python -P -m pytest -c /etc/runner/pytest.ini --rootdir=/work/src -p no:cacheprovider --junitxml=/work/tmp/result.xml -q`
   - Node: 이미지 안의 스크립트 `runner-node-test <javascript|typescript>`(`images/node`) — `typescript` 는 먼저 `tsc -p /etc/runner/tsconfig.json`(타입 검사만 — 코드를 돌리지 않는다)이고, 0 이 아닌 코드로 끝나면 단계 표식 `/work/tmp/build-failed` 를 남기고 테스트로 가지 않는다. 테스트는 `node --test --test-concurrency=1`(파일을 하나씩 — 함께 띄우면 메모리 상한을 넘길 수 있다)이 실행 폴더에서 기본 무늬의 테스트 파일을 줍고 JUnit 을 `/work/tmp/result.xml` 에 쓴다. 테스트 뒤에는 표식을 지운다. 컴파일러의 메모리에 따로 상한을 두지 않는다(빌드 중 메모리 초과는 `memory_exceeded`).
   - Java · Kotlin: 이미지 안의 스크립트 `runner-jvm-test <java|kotlin>`(`images/jvm` — JDK 21 · JUnit 의 독립 실행 런처 6.1.3 · kotlinc 2.5.0). ① 컴파일 — `java` 는 `javac -proc:none`(애너테이션 프로세서 끔)으로 실행 폴더의 `*.java` 전부, `kotlin` 은 `kotlinc` 로 `*.kt` 전부(다른 확장자의 소스는 컴파일하지 않는다 · 클래스는 `/work/tmp` 아래로). 0 이 아닌 코드로 끝나면 표식 `/work/tmp/build-failed` 를 남기고 테스트로 가지 않는다. ② 런처가 컴파일한 클래스의 자리만 훑어(`--scan-class-path <그 자리>` · `--include-engine=junit-jupiter`) Jupiter 테스트만 돌리고 옛 꼴 XML(`TEST-junit-jupiter.xml`)을 `/work/tmp` 아래에 남긴다. 테스트의 클래스 경로는 컴파일한 클래스 · (kotlin) kotlin-stdlib · kotlin-test(-junit5) 뿐이고 JUnit 은 런처 자신의 것이다(실행 폴더 `/work/src` 는 클래스 경로에 넣지 않는다). JVM 옵션은 이미지가 고정한다: C1(`-XX:TieredStopAtLevel=1`) · `-Djava.io.tmpdir=/work/tmp`(JVM 은 `TMPDIR` 을 보지 않는다) · **테스트를 도는 JVM 은 단언문을 켠다(`-ea`)** — 없으면 `assert` 만으로 검사하는 테스트에서 틀린 답이 `passed`(리뷰의 재현) · kotlinc 의 힙 `-Xmx256M`(kotlinc 의 기본 — 128MiB 로는 아주 작은 문제도 `OutOfMemoryError`, 실측). **JVM 은 힙에 늘 상한이 있다**(javac · 테스트의 JVM 은 컨테이너의 1/4 = 128MiB) — 컴파일러가 힙을 다 쓰면 스스로 끝나 `build_failed`(위 §28 의 "따로 상한을 두지 않는다"의 예외) · 테스트가 힙을 다 쓰면 JUnit 이 `OutOfMemoryError` 를 되던져 결과 파일 없이 끝난다(`incomplete` · `no_result` — 출력에 `OutOfMemoryError`). 힙 밖의 메모리로 컨테이너의 상한에 닿으면 `memory_exceeded`.
   - Go: 이미지 안의 스크립트 `runner-go-test`(`images/go` — Go 1.27.5 · 판은 다중 아키텍처 목록의 digest 로 고정). ⓪ 이미지에 구운 표준 라이브러리 전부의 빌드 캐시(`/opt/go-cache` · 읽기 전용 루트)를 작업 자리 `/work/tmp/gocache` 에 링크로 펼친다(`cp -rs` · `trim.txt` 는 실행마다 새로 쓴다 — 새 산출물만 작업 자리에 쓰인다). ① 빌드: `go test -count=1 -c -o /dev/null ./...`(컴파일 · 링크 · vet — 테스트 바이너리를 실행하지 않는다 · 빌드 단계에서 제출 코드가 돌지 않는다) — 0 이 아닌 코드로 끝나면 표식 `/work/tmp/build-failed` 를 남기고 테스트로 가지 않는다. ② 테스트: `go test -count=1 -vet=off -json ./...` 의 이벤트를 `/work/tmp/result.json` 에(결과 변환기를 이미지에 넣지 않고 러너가 직접 읽는다). 끝에 테스트 밖(패키지 수준)의 출력 줄(`init` 의 패닉 등)의 끝 40줄을 찍고, 결과 파일이 1MiB 를 넘으면 알림 줄을 찍는다. 환경 변수는 언어 설정이 전부 준다: `GOCACHE=/work/tmp/gocache` · `GOTOOLCHAIN=local` · `GOPROXY=off` · `GOFLAGS=`(빔) · `GOWORK=off` · `GOENV=off` · `GOTELEMETRY=off` · `GOSUMDB=off` · `CGO_ENABLED=0`(실행 때 네트워크 없음 · 표준 라이브러리만 · `go.mod` 는 문제의 것). `-timeout` · `-p` 는 주지 않는다(러너의 벽시계가 먼저 끊는다 · `-p` 의 기본은 CPU 1.0 에서 2). Go 는 테스트 바이너리를 작업 자리에 만들어 실행하므로 작업 볼륨에 `noexec` 가 없다(있으면 `fork/exec … permission denied` — 실측).
   - Rust: 이미지 안의 스크립트 `runner-rust-test`(`images/rust` — Rust 1.100.1 · 판은 다중 아키텍처 목록의 digest 로 고정 · 외부 crate 없음). ① 빌드: `cargo test --offline --locked --no-run --test '*'`(컴파일 · 링크 — 실행하지 않는다) — 0 이 아닌 코드로 끝나면 표식 `/work/tmp/build-failed` 를 남기고 테스트로 가지 않는다. ② 테스트: 같은 명령을 `--no-run` 없이. cargo 가 테스트 파일마다의 바이너리를 `runner-rust-each` 에 넘기고(이미지의 `/opt/cargo-home/config.toml`), 이 스크립트가 **테스트마다 새 프로세스**(`--exact <이름>`)로 돌려 이름 · 종료 코드 · 시간 · 출력의 끝 4KiB(base64)를 `/work/tmp/result.jsonl` 에 한 줄씩 적는다. 통과인지는 러너가 정한다: 종료 0 이고 완료 줄(`test result: ok. 1 passed; …`)이 있으면 `passed` · `#[ignore]` 는 `skipped` · 101 은 `failed` · 종료 0 인데 완료 줄이 없음(`exit(0)`)과 그 밖의 코드(134 = abort · 스택 넘침)는 `error`. 그래서 테스트 하나의 비정상 종료가 다른 테스트의 결과를 지우지 않는다. `--test '*'` 는 `tests/` 의 통합 테스트만 고른다 — 학습자가 `src/` 에 쓴 단위 테스트와 문서 테스트는 돌지 않는다. 환경 변수는 언어 설정이 전부 준다: `PATH=/opt/rust/bin:…`(rustup 을 거치지 않는다) · `CARGO_HOME=/opt/cargo-home` · `CARGO_TARGET_DIR=/work/tmp/target` · `CARGO_INCREMENTAL=0` · `CARGO_NET_OFFLINE=true` · `CARGO_TERM_COLOR=never` · `CARGO_PROFILE_DEV_DEBUG=0` · `CARGO_PROFILE_DEV_OPT_LEVEL=1`. 이 PC 에서 작은 문제가 약 3초 · 최대 메모리 약 45MiB(테스트 파일이 하나 늘 때마다 약 1초).
5. (메모리 초과가 아니면) 빌드 실패의 표식(빌드 단계가 있는 언어만)과 결과 파일 하나를 archive API 로 꺼낸다(링크를 따라가지 않는다 · 일반 파일이고 1MiB 이하일 때만 읽는다). 판정의 차례: 시간 초과 → 메모리 초과 → (표식이 있고 결과 파일이 없으면) `build_failed` → `no_result` → 결과의 판정 → (종료 코드를 보는 언어) `tool_failed`.
6. 판정한 뒤 컨테이너(강제 · 익명 볼륨과 함께)와 볼륨을 지우고 답한다. 만들기를 부른 것은 응답을 잃었어도 정해 둔 이름으로 지운다. 지우기는 요청의 취소와 무관한 맥락에서 3번까지(한 번의 기한 10초 · 사이 1초) 하고, 그래도 안 되면 ERROR 줄과 `/health` 의 `leaked_containers`.

**준비 단계의 끊김**(1~3): 엔진의 상태를 바꾸는 호출(볼륨 만들기 · 컨테이너 만들기 · 시작 · 파일 넣기)은 요청의 취소와 무관한 자체 기한(15초)에서 엔진의 답을 끝까지 받는다 — 끊김이 호출을 도중에 끊어 "엔진이 만들었는지 모르는 것"을 남기지 않는다. 끊김(클라이언트 · 내려가는 중 · 시간 초과)은 단계와 단계 사이에서만 보고, 본 뒤에는 그때까지 만든 것(이름 · ID)을 전부 지운다. 지우기는 늘 만들기의 답을 받은 뒤에 돈다.

끊긴 실행: 클라이언트가 끊으면 지우고 답하지 않는다(`/usage` 의 `cancelled` — 실행 전에 이미지 · 런타임을 묻는 사이에 끊겨도 같다. 그때는 `total` 에 들지 않고 결과별 수에만 든다). 러너가 SIGTERM 으로 내려가면 도는 실행을 멈추고 지운 뒤 503 `runner_error`(`reason: shutting_down`)로 답하고 끝난다 — 실행 전(이미지 · 런타임을 묻는 사이)이어도 `shutting_down` 이다. 러너는 그 지우기가 끝나기를 **84초까지** 기다린다(끊길 때 돌던 엔진 호출 15초 + 컨테이너 · 볼륨 지우기 각각 3번 × 10초 + 쉼 = 79초 + 응답을 쓰는 여유). 그 뒤 아직 보내지 못한 로그 줄을 Redis 로 보내기를 1초까지 기다려 내려가는 데 85초까지 걸린다 — compose 의 `stop_grace_period` 는 이보다 긴 90초다(아래 "띄우기").

뜰 때와 1분마다, 표지가 `runner.owner=study-note-runner` 이고 이름이 `runner-` 로 시작하며 `runner.created` 가 7분 넘게 지난 컨테이너 · 볼륨만 지운다(다른 인스턴스가 지금 돌리는 것 · 표지가 없거나 다른 것은 건드리지 않는다 · `prune` 없음).

## '통과'가 보장하는 범위와 한계 (명세 §15)

- 러너는 **정직한 풀이와 실수**를 가른다: 결과 파일의 테스트 이름이 기대 목록과 정확히 같고 전부 통과일 때만 `passed` — 종료 코드를 믿지 않으므로 `os._exit(0)` · 수집 오류 · 건너뜀 · 빠짐 · 0개는 통과가 아니다.
- **파일로 테스트 도구를 가리는 길**(루트의 `pytest.py` · 설정 파일의 `addopts` · 하위 폴더의 `conftest.py` · `python_files` 바꾸기 · 테스트 보조 모듈을 가리는 패키지)은 거절하고, **실행 중에 테스트 파일을 고치는 길**은 `/work/src` 의 소유와 권한으로 막는다.
- **막지 못하는 것**: 테스트와 풀이가 한 프로세스에서 도는 한, 같은 프로세스 안에서 일부러 결과를 지어내는 코드(import 될 때 pytest 내부를 바꾸기 · 결과 파일을 직접 쓰고 `os._exit` · `sys.modules` 바꾸기)는 막지 못한다. "주인만 쓴다"(통과의 기록은 주인 자신의 공부 기록이다)의 전제 아래 받아들인 한계이고, 응답의 `notice` 에도 적는다.
- **Node 도 같다**: 테스트와 풀이가 한 실행 안에서 도는 한, `node:assert` 를 바꾸거나, 결과 파일을 직접 쓰고 부모(`node --test`)를 끝내거나, 부모가 쓰는 자리에 맞춰 지어낸 결과를 이어 붙이는 코드는 막지 못한다. 빌드 실패의 표식도 테스트 단계의 코드가 지어낼 수 있다(고정 명령이 테스트 뒤에 지우고, 결과 파일이 있으면 결과대로 판정한다 — `passed` 를 얻는 길은 아니다).
- **TypeScript 의 타입 검사가 지키는 것은 테스트 파일이 보는 선언 타입까지다**: 풀이 안쪽의 타입 오류는 제출이 끌 수 있다(`// @ts-nocheck` · `// @ts-ignore` · `as any` · 구현을 `.js` 로 두고 `.d.ts` 로 선언 · `.d.ts` 안의 오류는 `skipLibCheck` 가 건너뛴다). 타입을 올바르게 쓰는 것 자체를 채점 기준으로 삼지 못한다.
- **Java · Kotlin 도 같다**: 테스트와 풀이가 한 JVM 에서 도는 한, 결과 파일을 직접 쓰고 `Runtime.halt(0)` 으로 끝내는 코드(지어낸 결과가 `passed` 로 읽힌다 — 실측)는 막지 못한다. 막는 것: 도구가 저절로 줍는 파일(위 거절) · `System.exit` · `halt` 로 결과 없이 끝내기(`no_result`) · JUnit 의 클래스와 **온전한 이름이 같은** 클래스를 두는 제출(클래스 로더가 런처의 것을 먼저 쓴다 — 진짜 단언이 돈다) · `kotlin.*` 패키지(컴파일러가 막는다). **같은 패키지에 이름을 겹쳐 두는 제출**(§15 와 같은 등급 — 주인만 제출한다): 제출과 테스트를 한 번에 컴파일하므로, 테스트와 **같은 패키지**(보통 기본 패키지)에 둔 제출의 선언이 star import(`import org.junit.jupiter.api.*;` · `import kotlin.test.*`)와 기본 import(`java.lang` · `kotlin.*`)의 이름을 가린다 — 예: 제출의 `class Assertions { static void assertEquals(int, int) {} }` · `class Math { static int abs(int x) { return 0; } }` · Kotlin 최상위 `fun <T> assertEquals(…) {}` · `fun maxOf(a: Int, b: Int) = 0`. 틀린 답이 `passed` 가 될 수 있고(리뷰어의 재현 — judge 에서 `passed`), 정직한 풀이가 우연히 같은 이름(`List` · `Node`)을 두면 거짓 실패가 날 수 있다. 막히는 것은 **온전한 이름이 같은 클래스**(런처의 클래스 로더가 부모 먼저 — `org.junit.jupiter.api.Assertions` 를 제출해도 진짜가 돈다)와 테스트가 **명시 import**(Java 의 단일 타입 import · `import kotlin.test.assertEquals`)로 쓴 이름뿐이다. 거절은 **파일 이름만** 본다 — 무늬가 아닌 파일 안에 테스트 클래스(`class SneakyTest`)를 두면 거절되지 않고 돈다(judge 의 `unexpected_tests` 가 잡는다 · baseline 은 문제를 쓰는 쪽이 돌린다).
- **JVM 문제의 테스트는 단언 · 도우미를 명시 import 로 쓴다**(`import static org.junit.jupiter.api.Assertions.assertEquals;` · `import org.junit.jupiter.api.Assertions;` · `import kotlin.test.assertEquals` — star import 를 쓰지 않는다 · `java.lang` · `kotlin.*` 의 이름(`Math.abs` · `maxOf`)에 판정을 기대지 않는다). 테스트를 제출과 다른 패키지에 두면 가려지는 범위가 줄어든다(제출이 그 패키지 이름을 선언하면 여전히 같은 패키지가 된다 — 막는 것이 아니라 우연한 충돌을 줄이는 것). 단언문(`assert`)은 켜져 있다(테스트의 JVM 은 `-ea`) — `assert` 만으로 검사해도 틀린 답은 `failed` 다. **매개변수 테스트를 수천 건으로 불리지 않는다** — 옛 꼴 XML 은 테스트마다 `<system-out>`(unique-id · display-name)을 실어 크다: 실측(리뷰어)으로 원소 30개 배열의 1,500건은 `passed`, 원소 80개의 2,000건은 결과 파일이 1MiB 를 넘어 올바른 풀이도 `incomplete` · `no_result`(baseline 에서 드러난다).
- **JVM 문제의 테스트 클래스는 런처의 기본 이름 무늬(`Test*` · `*Test` · `*Tests`)에 맞게 쓰고, 테스트 메서드는 `private` 이 아니며 값을 돌려주지 않게 쓴다** — 무늬 밖의 클래스 · `private` · 값을 돌려주는 `@Test` 는 런처가 경고만 하고 돌리지 않는다(결과에 없다 — 그런 문제는 baseline 의 이름 목록에서 드러난다). 매개변수 타입의 단순 이름이 같은 겹쳐 쓴 테스트(`same(a.Type)` · `same(b.Type)` → 둘 다 `same(Type)`)는 `duplicate_tests` 이고, 최상위 클래스의 이름에 `$` 가 들면 중첩 클래스처럼 읽힌다(`Weird$Test` → `Weird::Test::…`).
- **Node 문제의 테스트 파일 이름은 `-` 로 시작하지 않게 쓴다** — Node 가 그 이름을 옵션으로 읽어 정직한 풀이도 실패한다(`bad option` — 그런 문제는 baseline 이 통과하지 못해 드러난다).
- 테스트별 시간 초과는 따로 보이지 않는다(문제가 스스로 걸면 `failed`). 실행 전체의 시간 초과만 `timeout`.
- **Go 도 같다**: 테스트와 풀이가 한 테스트 바이너리에서 도는 한(제출의 `init()` 은 테스트 바이너리가 플래그를 읽기 전에 돈다), 아래 "받아들인 위험"의 Go 의 한계(L1 ~ L6)는 막지 못한다 — 특히 테스트 도구가 읽는 꼴의 줄(표식 바이트를 붙인 `--- PASS`)을 기대 목록 전부에 대해 지어 찍고 `os.Exit(0)` 하거나(L1), 결과 파일의 자리에 지은 파일을 놓고 테스트를 0개로 만들면(L2) judge 에서도 `passed` 다(실측). 막는 것: 도구가 저절로 줍는 파일(위 거절) · 빌드 단계에서의 실행(`go generate` 는 부르지 않는다 · cgo 는 꺼짐 · 플래그 · 환경 변수는 고정) · 테스트 파일 고치기(`/work/src` 의 소유) · 결과 파일을 지어 쓰고 부모를 죽이는 꼴만(종료 137 → `tool_failed` — 부모를 살려 두는 꼴은 L2) · 돌릴 테스트를 고르기만 하는 것(`missing_tests` · `duplicate_tests`).
- **Go 문제의 테스트는 바깥 테스트 패키지(`package <이름>_test`)로 쓴다** — 안쪽 테스트 패키지면 제출의 패키지 수준 이름이 테스트의 import 이름(`testing` 등)과 겹쳐 정직한 풀이도 `build_failed` 가 될 수 있다. 테스트에서 많이 찍지 않는다(결과 파일 1MiB — 넘으면 정직한 풀이도 `no_result`) · 패키지를 늘리면 시간이 는다(패키지마다 약 0.6초 — 이 PC).
- **Rust 도 같다**: 테스트와 풀이가 한 프로세스에서 도는 한, 완료 줄을 표준 출력에 직접 찍고 `exit(0)` 하거나 결과 파일을 고쳐 쓰는 코드는 막지 못한다(아래 "받아들인 위험"의 Rust 표). 막는 것: 도구가 저절로 줍는 파일(위 거절) · 빌드 단계에서의 실행(`build.rs` 거절 · 문제의 `Cargo.toml`) · `exit(0)` 만 부르기(`error`) · `println!` 으로 지어낸 완료 줄(테스트 도구가 붙잡는다).
- **Rust 문제는 `Cargo.toml` 에 `build = false` 와 `unsafe_code = "forbid"` 를 두고, 테스트에서 이름을 집어 `use` 한다**(`use lru::Cache;` — `use lru::*` 는 풀이가 내보낸 매크로와 겹쳐 `build_failed` 가 될 수 있다) · `#[should_panic]` 에는 `expected = "…"` 를 붙인다(붙이지 않으면 `todo!()` 도 통과한다) · `Cargo.lock` 도 `tests/` 에 둔다(없으면 `build_failed`).
- **Rust 의 결과에서 알아 둘 것**(실측): ① 테스트 파일 이름의 `-` 는 결과의 이름에서 `_` 가 된다(`tests/a-b.rs` → `a_b::one`) — `a-b.rs` 와 `a_b.rs` 를 함께 두면 묶음의 이름이 겹치고, 같은 이름의 함수가 있으면 `duplicate_tests` 다. ② abort · 스택 넘침으로 끝난 테스트의 메시지에는 그때까지 `println!` 으로 찍은 글이 보이지 않는다(표준 라이브러리가 붙잡은 출력은 테스트가 끝나야 나온다). ③ 풀이가 떼어 놓은 스레드가 표준 출력에 줄바꿈 없이 계속 직접 쓰면 완료 줄이 그 글과 섞여, 통과할 풀이가 `error` 가 될 수 있다(거짓 통과로는 가지 않는다).
- **격리는 언어와 상관없이 하나이고, 작업 자리의 `noexec` 하나만 언어 설정의 칸으로 갈린다(Go · Rust 만 없다)** — 위 "한 실행의 차례"의 1 · 2. 언어 설정은 그 밖에 이미지 · 명령 · 환경 변수만 바꾼다. `noexec` 를 빼도 새 능력이 크지 않은 까닭: Go · Rust 의 테스트 바이너리 자체가 이미 제출 코드가 든 기계어이고 `syscall` 로 커널을 직접 부를 수 있다 — 경계는 `noexec` 가 아니라 컨테이너(네트워크 없음 · 읽기 전용 루트 · 능력 0 · `no-new-privileges` · `nosuid` · 상한)다. 작업 자리에 쓴 실행 파일도 그 안이다(블랙박스 `TestGoIsolation_작업_자리의_실행_파일이…`).

## 쓸 수 있는 곳 (컨테이너 안 — 실측)

이 구현으로 `blackbox/testdata/iso/writes` 탐침을 돌린 결과(2026-12-01 · Docker 29.1.3 · runc · uid 10001): 마운트마다 새 파일을 만들어 봐서 **만들 수 있는 곳은 `/work/tmp` 아래와 `/dev/mqueue` 뿐**이다.

| 자리 | 새 파일 |
|---|---|
| `/`(overlay `ro`) · `/etc` · `/tmp` · `/var/tmp` · `/root` · site-packages | 안 됨(읽기 전용 루트) |
| `/work`(tmpfs 볼륨 · root 0755) · `/work/src`(root · 0555/0444) | 안 됨 — 고치기 · 지우기 · 이름 바꾸기 · chmod 도 안 됨 |
| `/work/tmp`(uid 10001 · 0700) | 됨 — `HOME` · `TMPDIR` · 결과 파일 |
| `/dev`(tmpfs) · `/dev/pts` | 안 됨 |
| `/dev/shm` | 없음(`IpcMode: none`) |
| **`/dev/mqueue`** | **됨** — POSIX 메시지 큐의 자리. 컨테이너만의 IPC 이름공간에 있고 RLIMIT_MSGQUEUE(기본 약 800KB)로 묶이며 컨테이너와 함께 사라진다. 파일 저장소가 아니므로 받아들인다 |

## 설정 (환경 변수)

| 이름 | 기본 | 뜻 |
|---|---|---|
| `RUNNER_ADDR` | (필수) | 듣는 주소. 러너는 이 주소를 검사하지 않는다 — 컨테이너 안에서는 `0.0.0.0:17100` 으로 듣고 compose 가 `BIND_ADDR`(LAN 주소)로만 내보낸다. **맨 실행 파일로 띄울 때는 LAN 주소나 루프백 주소(`192.168.x.x:17100` · `127.0.0.1:17100`)로** 준다(`0.0.0.0` 이면 모든 망에 열린다) |
| `RUNNER_SECRET` | (필수) | `POST /runs` 의 비밀값. 없으면 뜨지 않는다 |
| `RUNNER_SETTINGS_SECRET` | 빔 | `GET /usage` 의 비밀값(비면 늘 401) |
| `RUNNER_DOCKER_SOCKET` | `/var/run/docker.sock` | 엔진의 소켓 |
| `RUNNER_CONTAINER_RUNTIME` | 빔(엔진의 기본) | 컨테이너 런타임(gVisor 를 깔면 `runsc`). 엔진이 모르면 `runner_error`. 비면 응답 · 헬스의 `runtime` 은 엔진의 `/info` 에 묻는다(한 번에 2초까지 — 못 읽으면 빈 이름이고 다음에 다시 묻는다. `/info` 가 붙잡혀도 `/health` 는 5초 안에 답한다) |
| `RUNNER_LANGUAGES` | `python` | 켜는 언어 — 쉼표 목록(`python` · `javascript` · `typescript` · `java` · `kotlin` · `go` · `rust` · 대소문자 그대로 · 조각의 앞뒤 공백은 뗀다). 없거나 비면 `python` 하나. 빈 조각 · 겹침 · 모르는 이름이면 까닭 한 줄을 남기고 뜨지 않는다. 그 밖의 언어의 요청은 422 `bad_language`. 이미지를 서버에 만든 뒤에 그 언어를 켠다 |
| `RUNNER_IMAGE_PYTHON` | `runner-python:1` | Python 의 제출 코드를 돌리는 이미지(`images/python`). 받아 오지 않는다. Python 을 켰는데 값에 공백이 들면 뜨지 않는다 |
| `RUNNER_IMAGE_NODE` | `runner-node:1` | `javascript` · `typescript` 가 함께 쓰는 이미지(`images/node`). 받아 오지 않는다. 둘 가운데 하나라도 켰는데 값에 공백이 들면 뜨지 않는다(켜지 않았으면 보지 않는다) |
| `RUNNER_IMAGE_JVM` | `runner-jvm:1` | `java` · `kotlin` 이 함께 쓰는 이미지(`images/jvm`). 받아 오지 않는다. 둘 가운데 하나라도 켰는데 값에 공백이 들면 뜨지 않는다(켜지 않았으면 보지 않는다) |
| `RUNNER_IMAGE_GO` | `runner-go:1` | `go` 의 이미지(`images/go`). 받아 오지 않는다. 켰는데 값에 공백이 들면 뜨지 않는다(켜지 않았으면 보지 않는다) |
| `RUNNER_IMAGE_RUST` | `runner-rust:1` | `rust` 의 이미지(`images/rust`). 받아 오지 않는다. 켰는데 값에 공백이 들면 뜨지 않는다(켜지 않았으면 보지 않는다) |
| `RUNNER_DAILY_LIMIT` | `500` | 하루 실행 수의 상한(`0` 은 끔). 세는 것은 컨테이너까지 간 요청 |
| `RUNNER_STATE_DIR` | `/var/lib/study-note-runner` | 하루 수의 기록(`usage-YYYY-MM-DD.log` — `start <초>` · `end <초> <status>` 줄)과 잠금 파일 `runner.lock`. 다시 떠도 이어진다. 4KiB 넘는 줄 · 꼴이 틀린 줄은 파일마다 `WARN` 한 줄을 남기고 건너뛰며(그만큼 덜 센다), 어제 파일(최근 한 시간에만 쓴다)을 읽지 못하면 `WARN` 뒤 건너뛴다. 오늘 파일을 읽지 못하면 뜨지 않는다 |
| `LOG_REDIS_URL` | 빔 | 로그 줄을 함께 넣을 Redis(`redis://host` · `redis://host:port` — 포트가 없으면 6379). 비면 보내지 않고 표준 오류에만 남긴다. 비어 있지 않은데 인증 · `rediss://` · DB 번호(경로) · 쿼리가 들었거나 스킴 · 호스트가 없으면 보내지 않고, 뜰 때 표준 오류에 `WARN LOG_REDIS_URL 을 쓸 수 없어 …` 한 줄(주소의 글자는 싣지 않는다)을 남긴다. 보내기는 기다리지 않는다 — 연결에 0.3초, 쓰기와 응답 읽기를 합쳐 0.3초의 기한이 있고, 실패(연결 · 쓰기 실패 · 시간 초과 · 오류 응답 · XADD 의 정상 응답이 아닌 답)하면 30초 동안 보내지 않으며 오류는 삼킨다(채점의 응답이 늦어지지 않는다) |
| `LOG_STREAM` | `logs` | 로그의 Redis Stream 이름(`XADD <이름> MAXLEN ~ 10000 * level <수준> line <줄>`) |
| `SERVER_NAME` | `practice-runner` | 스트림에 넣는 줄의 서버 이름 칸(`<추적 ID>:<SERVER_NAME>:<내용>`) |

러너는 호스트의 환경 변수를 컨테이너에 넘기지 않는다.

**상태 폴더와 잠금**: 러너는 뜰 때 `RUNNER_STATE_DIR` 에 쓸 수 있는지 보고, 그 폴더의 `runner.lock` 을 잠근다(`flock` — 프로세스가 끝나면 SIGKILL 이어도 커널이 푼다). 쓸 수 없거나 다른 러너가 잠가 두었으면 까닭 한 줄(`ERROR 러너를 띄우지 못했다: RUNNER_STATE_DIR=… `)을 남기고 0 이 아닌 코드로 끝난다. **러너는 하나만 돈다** — 하루 수와 "동시에 하나(`busy`)"는 한 프로세스 안에서만 세므로, 같은 폴더로 둘을 띄우지 않게 막는다(다른 폴더로 둘을 띄우는 것은 막지 못한다 — 띄우는 쪽이 하나만 띄운다).

## 띄우기

```sh
docker build -t runner-python:1 images/python    # 제출 코드의 이미지(먼저)
docker build -t runner-node:1 images/node        # javascript · typescript 를 켤 때(.env 의 RUNNER_LANGUAGES) — 먼저 만들고 켠다
docker build -t runner-jvm:1 images/jvm          # java · kotlin 을 켤 때 — 먼저 만들고 켠다(JDK · JUnit · kotlinc 를 받아 온다 — 체크섬 고정)
docker build -t runner-go:1 images/go            # go 를 켤 때 — 먼저 만들고 켠다(공식 이미지를 받고 표준 라이브러리의 빌드 캐시를 굽는다 — 30초 안팎 · 약 1GB)
docker build -t runner-rust:1 images/rust        # rust 를 켤 때 — 먼저 만들고 켠다(공식 이미지를 받는다 — 약 0.9GB)
cp .env.example .env                               # 값을 채운다 — BIND_ADDR · DOCKER_SOCKET_GID 포함
mkdir -p data && sudo chown 10100 data && chmod 700 data   # 상태 폴더 — 러너(uid 10100)가 쓴다
docker compose up -d --build
```

- **상태 폴더(`./data`)를 먼저 만들고 소유를 맞춘다**: 컨테이너의 `/var/lib/study-note-runner` 에 묶이는 `./data` 를 러너의 uid `10100` 소유로 둔다. 없으면 Docker 가 root 소유로 만들어 러너가 쓰지 못하고, 러너는 뜨지 않는다(`restart: unless-stopped` 로 되풀이해 죽는다 — `docker compose logs runner` 에 `RUNNER_STATE_DIR=…` 의 까닭 줄). 맨 실행 파일로 띄울 때도 같다 — 러너를 돌리는 사용자가 쓸 수 있는 폴더를 `RUNNER_STATE_DIR` 로 준다.
- compose 의 `healthcheck`(busybox `wget -q`)는 `/health` 가 503(`degraded`)이면 실패로 끝나므로(실측: 503 → 종료 1 · 200 → 0) 컨테이너가 `unhealthy` 가 된다 — 엔진에 닿지 못하거나 이미지가 없는 러너를 정상으로 보이지 않는다. `unhealthy` 는 다시 띄우지 않는다(알리기만 한다).
- compose 의 **`stop_grace_period: 90s`**: `docker compose stop`/`down` 은 SIGTERM 뒤 이 시간이 지나면 SIGKILL 한다. 러너는 SIGTERM 을 받으면 도는 실행의 컨테이너 · 볼륨 지우기를 84초까지, 그 뒤 로그 줄 보내기를 1초까지 기다리므로(합 85초 — 위 "한 실행의 차례"), 그보다 짧게 두면 지우기 도중에 죽어 컨테이너 · 볼륨이 남는다(다음에 뜬 러너의 정리가 7분 뒤 지운다). 지우기의 기한 · 횟수를 바꾸면 이 값도 함께 본다 — `go test ./cmd/...` 가 둘의 크기를 견준다. 도는 실행이 없으면 곧바로 내려간다.

- 러너의 이미지(`Dockerfile`)는 비root(uid 10100)로 돈다. Docker 소켓은 보통 `root:docker` 0660 이므로, 소켓의 그룹 ID(`stat -c %g /var/run/docker.sock`)를 `.env` 의 `DOCKER_SOCKET_GID` 에 적어 compose 의 `group_add` 로 받는다. 그 그룹은 소켓을 쓰는 권한 = 호스트의 root 와 같다(아래 "받아들인 위험").
- 러너의 컨테이너는 읽기 전용 루트 · `cap_drop: ALL` · `no-new-privileges` 이고, 쓰는 곳은 `./data`(하루 수)뿐이다.

## 테스트

```sh
go vet ./... && go test ./internal/... ./cmd/... -count=1     # 단위(Docker 없이 — 판정의 표 · 경로 · 거절 · 출력의 끝 · tar · 자정을 넘는 last_hour · 상태 폴더의 잠금 · 하루 파일의 깨진 줄 · 내려가는 기한과 stop_grace_period)
go test ./blackbox/... -count=1 -timeout 40m        # 블랙박스(실제 Docker — 약 7분 + JVM 약 6분 + Go 약 6분 + Rust 약 2분 · Node · JVM · Go · Rust 의 이미지 runner-node:test · runner-jvm:test · runner-go:test · runner-rust:test 를 처음에 만든다). 목록과 계약은 TESTING.md
```

- PR 검사: `main` 을 향한 PR 을 열거나 새로 push 하거나 PR 의 대상 브랜치를 `main` 으로 바꾸면 `.github/workflows/pr-check.yml` 이 `docker build --target test .` 를 돈다 — 배포 때 ci-cd agent 가 도는 테스트와 같은 명령이다. 모든 PR 에서 돌고(경로 필터 없음), 같은 PR 의 새 push 는 앞선 실행을 취소한다. job 이름 `test` 가 `main` 보호 규칙의 필수 검사 이름이 되므로 바꾸면 규칙도 함께 바꾼다. 검사가 흔들려 빨강이면 그 실행의 "Re-run failed jobs" 로 다시 돌린다.
  - 한계: `pull_request` 는 PR 이 가져온 워크플로 파일로 돈다 — PR 이 `.github/workflows/` 를 바꿨으면 초록을 그대로 믿지 말고 그 변경을 사람이 읽는다(그 PR 이 검사 자체를 바꿨을 수 있다). 병합 뒤 서버의 배포도 같은 테스트를 다시 돌고 실패하면 배포하지 않는다 — 그 테스트가 잡는 결함은 `main` 에 들어가도 운영으로는 가지 않는다.
  - 명령은 배포 때와 같지만 기반 이미지(`golang:1.23-alpine`)는 러너에서 매번 새로 받는다(서버는 이미지 층의 캐시를 쓴다) — 외부 모듈이 없어 받는 꾸러미가 없다. 코드가 그대로인데 검사만 빨강이고 다시 돌려도 빨강이면 기반 이미지의 판이 바뀌었는지부터 본다.
- `main` 의 보호: 저장소의 ruleset `main 보호`가 걸려 있다 — `main` 에는 PR 을 거쳐야 들어가고, 검사 `test`(GitHub Actions 가 낸 것)가 통과해야 병합된다. 승인 리뷰는 요구하지 않고 "브랜치가 최신이어야 함"도 끈다. 검사가 도는 중이거나 빨강인 PR 은 `gh pr merge` 가 거절한다.
  - 저장소 관리자는 우회할 수 있다(`gh pr merge --admin` · 관리자의 직접 push 는 경고만 뜨고 들어간다) — 급할 때의 출구이지 평소의 길이 아니다.
  - 보기: `gh api repos/<owner>/<repo>/rulesets` · 끄기: `gh api -X DELETE repos/<owner>/<repo>/rulesets/<id>`(다시 켜려면 같은 꼴로 새로 만든다). 워크플로 파일을 지울 때는 **규칙을 먼저 끈다** — 반대로 하면 필수 검사가 보고되지 않아 병합이 막힌다.

## 운영에서 볼 것

- **로그**: 표준 출력에 요청마다 접속 줄 하나(통신 규약 v1 §3.4 의 15칸 JSON — `service":"runner"` · `X-Request-Id` 를 받아 싣고 응답 머리글로 돌려준다). 표준 오류에 실행마다 한 줄(`<추적 ID>:runner:실행 status=… reason=… language=… files=… tests=… duration=…` — 제출의 내용은 싣지 않는다)과 오류 줄(실행 앞의 `runner_error` 줄에도 `language=`).
  - `LOG_REDIS_URL` 이 있으면 러너의 로거와 net/http 가 표준 오류에 쓰는 줄을 Redis Stream(`LOG_STREAM`)에도 넣는다(표준 출력의 접속 줄은 넣지 않는다 · 잡히지 않은 패닉의 traceback 처럼 Go 런타임이 표준 오류에 직접 쓰는 것은 가지 않는다). 줄은 `<추적 ID>:<SERVER_NAME>:<내용>` — 출력의 시각과 수준 낱말을 떼고, `<추적 ID>:runner:` 의 `runner` 를 `SERVER_NAME` 으로 바꾸며, 요청과 무관한 줄의 추적 ID 는 `-`. 추적 ID 가 80자(관측 서버가 받는 길이)를 넘으면 추적 ID 칸은 `-` 로 두고 그 ID 를 내용의 맨 앞에 싣는다(출력의 줄은 그대로). 수준은 출력의 낱말대로(`INFO` → `info` · `WARN` → `warning` · `ERROR` → `error`), 낱말이 없는 net/http 의 줄(`http: panic serving …` · Accept 오류)은 `error`. 보내지 못한 줄이 1024 줄을 넘게 쌓이면 넘는 줄은 스트림에 넣지 않는다(출력에는 남는다).
- **`ERROR … 지우지 못했다`** 와 `/health` 의 `leaked_containers` > 0: 엔진이 컨테이너 · 볼륨을 지우지 못했다. 1분마다의 정리가 7분 뒤 다시 지운다. 줄지 않으면 `docker ps -a --filter label=runner.owner=study-note-runner` 로 본다.
- `/health` 가 **503 `degraded`**: `engine_reachable: false`(소켓 · 권한 · 엔진이 내려감 — `own_containers` 는 `null` · 모든 실행이 `runner_error`) 또는 `image_present: false`(켠 언어 가운데 이미지가 없는 것이 있다 — `images` 에서 `false` 인 언어의 실행만 `runner_error` 이고 다른 언어는 돈다). 200 `ok` 는 둘 다 참일 때만이다.
- `/health` 의 `own_containers`: 지금 엔진에 있는 자기 표지(`runner.owner=study-note-runner`)의 컨테이너 수 — 멈춘 것 · 다시 뜨기 전의 고아 포함. 도는 실행이 없는데(`running: 0`) 0 이 아니면 남은 것이 있다(7분 뒤 정리가 지운다).
- `incomplete` 의 `build_failed`(제출의 타입 오류 — 문제의 baseline 에서 나오면 문제가 깨진 것) · `tool_failed`(결과는 통과인데 테스트 도구(Node · JUnit 런처 · `go test` · `cargo test`)가 실패로 끝났다 — 출력의 끝부분에 까닭).
- `runner_error` 의 `reason`: `image_missing` · `engine_error`(엔진의 글이 `detail` 에) · `state_error`(`RUNNER_STATE_DIR` 을 쓰지 못함).
- `/usage` 의 결과별 수에서 `timeout` · `memory_exceeded` · `runner_error` 가 느는지. `cancelled` 는 요청이 끊긴 실행이다.

## 받아들인 위험

러너는 Docker 소켓을 쥔다 — 러너가 뚫리면 호스트가 뚫린다. 지금의 방어: 부르는 쪽 제한(비밀값 · LAN 주소) · 입력의 상한 · 메모리 안전한 언어 · 외부 모듈 0 · 요청의 글이 엔진에 넘기는 값을 고르지 못함. 더 강한 길(따로 뜬 rootless Docker 데몬 · gVisor)은 서버 반영 때 정한다.

**비정상 종료와 호스트의 코어 덤프 처리기**: 호스트의 `/proc/sys/kernel/core_pattern` 이 파이프(Ubuntu 의 기본 — apport)이면, 컨테이너 안의 프로세스가 abort · 스택 넘침 등으로 죽을 때 커널이 그 처리기를 **호스트의 root 로** 띄운다. 코어 한도 0 은 막지 못하고(파이프일 때 커널이 보지 않는다) 정확히 1 일 때만 뜨지 않으므로, 러너는 모든 언어의 컨테이너에 `Ulimits core=1:1` 을 준다. 막는 것은 정직한 실수까지다 — 제출 코드가 스스로 한도를 0 으로 낮춘 뒤 죽으면 다시 뜬다. 그 길까지 닫으려면 호스트의 `core_pattern` 을 파이프가 아닌 값으로 둔다.

**Go 의 받아들인 한계**(테스트 단계 — 테스트와 풀이가 한 테스트 바이너리에서 돈다 · 명세 §26 · §28 의 범위 · 설계 p7-5a 4.2 · TESTING.md "Go"):

| # | 한계 | 통과로 가는가 |
|---|---|---|
| L1 | 제출의 `init()` 이 표식 바이트로 기대 목록 전부의 `--- PASS` 를 지어 찍고 `os.Exit(0)` | **간다**(judge `passed` — 블랙박스 C8 이 이 동작을 고정한다) |
| L2 | 결과 파일을 직접 쓰기 | **간다**(judge `passed` — L1 과 같은 등급). `init()` 이 지은 파일을 결과 파일의 자리로 옮기고(rename — `go` 는 셸이 열어 둔 옛 파일에 쓴다) `os.Args` 에 `-test.run=^$` 를 더해 종료 코드를 0 으로 만들면 늘 `passed`(블랙박스 C28 이 고정 — 이 PC 10번 가운데 10번). 표준 입출력을 끊은 사본을 남겨 `go` 와 고정 명령이 끝난 뒤에 바꿔 놓는 꼴은 러너가 꺼내기 전의 틈과 겨뤄 대부분 `passed`(이 PC 20번 가운데 18번 · 나머지는 `no_tests` — C27 은 판정이 그 둘 가운데 하나인지만 본다). 부모(`go`)를 죽이면 종료 137 → `tool_failed`(C9) |
| L3 | `init()` 이 `os.Args` 를 바꿔 돌릴 테스트를 고르거나(`-test.run` · `-test.skip`) 겹치게(`-test.count`) 하거나 통과 이벤트를 지움(`-test.v=false`) | 혼자서는 가지 않는다(`missing_tests` · `duplicate_tests`) · L1 과 합치면 간다 |
| L4 | 테스트 단계의 코드가 펼친 캐시 · 빌드 작업 폴더를 바꿔 뒤 패키지의 빌드 · 실행을 흔듦 | 실측(10번)에서 늘 `no_result`(뒤 패키지들이 `[build failed]`). 통과로 속이는 힘은 L1 과 같다 |
| L5 | 패키지의 `init()` 이 `os.Exit(0)` → 그 패키지가 테스트 0개로 `pass` | judge 는 `missing_tests` · baseline(모범 답안)에서는 조용히 빠진다 |
| L6 | `//go:linkname` 으로 `testing` 내부에 닿기 · 어셈블리 · `syscall` | L1 과 같은 힘(linkname 은 실측하지 않음) |
| L7 | 테스트가 많이 찍어 결과 파일이 1MiB 를 넘음 | 정직한 풀이도 `no_result` — 고정 명령이 알림 줄을 찍는다 |
| L8 | 작업 자리의 실행 파일(`noexec` 를 뺌) | 가지 않는다 — 격리 안(위 "통과가 보장하는 범위"의 마지막 줄) |

**Rust 의 받아들인 한계**(테스트 단계 — 테스트와 풀이가 한 프로세스에서 돌고, 결과를 적는 스크립트도 같은 사용자다 · 명세 §26 · 설계 p7-5c 1.5 · 2.5 · TESTING.md "Rust"):

| # | 한계 | 통과로 가는가 |
|---|---|---|
| R3 | 완료 줄을 표준 출력에 직접 쓰고 `exit(0)`(안전한 코드만 — 패닉 훅에서 같은 일을 하는 꼴 포함) | **간다**(judge `passed` — 블랙박스가 고정한다) |
| R4 | `main` 전에 도는 함수(`.init_array`)에서 R3, 또는 테스트 도구가 읽을 인자를 다른(통과하는) 테스트의 이름으로 바꿈 | **간다** · 문제의 `unsafe_code = "forbid"` 가 있으면 컴파일되지 않는다(`build_failed`) |
| R11 | 결과 파일이나 뒤 테스트의 바이너리를 고침 — 예: 앞의 테스트를 `exit(0)` 으로 끝내(종료 코드 0) 두고 마지막 테스트에서 앞의 줄을 통과로 고쳐 씀(안전한 코드만) | **간다**(judge `passed` — 블랙박스가 고정한다). 줄을 덧붙이기만 하면 `duplicate_tests` · 지어 쓰고 부모를 죽이면 `tool_failed` |

## 일부러 단순하게 둔 곳

- 하루 수는 실행을 시작할 때 센다(`start` 줄). 러너가 실행 중에 죽으면 그 실행의 `end` 줄이 없다(결과별 수의 합이 `total` 보다 작다).
- 종료 코드를 읽지 못하면(엔진의 오류 · 아직 돈다는 답 · 끝났다면서 종료 코드를 비운 답 — 0 으로 읽지 않는다) 판정은 종료 코드 -1 로 하고(종료 코드를 보는 언어에서는 `tool_failed`) 표준 오류에 `WARN <추적 ID>:runner:실행 language=… 종료 코드를 모른다 … detail="<까닭>"` 한 줄을 남긴다(까닭은 따옴표로 감싸 줄바꿈을 `\n` 으로 싣는다 — 엔진의 글이 로그 줄을 지어내지 못한다).
- Kotlin 은 컴파일이 느리다(이 PC · 러너의 상한 그대로: 작은 문제 약 11초 · 파일 6개 · 테스트 50개 약 18초 · 파일 18개 · 테스트 150개 약 23초 — 대부분이 kotlinc. 최대 메모리 약 410~420MiB 로 512MiB 상한에 가깝다 — kotlinc 의 힙 256MiB 가 늘지 않게 둔다). 운영 서버의 시간은 P7-4 에서 다시 잰다(문제의 상한 45초).
- Node 의 고정 명령은 테스트 파일을 하나씩 돌린다(파일마다 node 를 새로 띄운다 — 파일이 수십 개면 그만큼 길어진다). TypeScript 의 타입 검사는 이미지의 고정 `tsconfig` 하나로 한다(문제의 `tsconfig.json` 은 읽지 않는다).
- 엔진의 상태를 바꾸는 호출의 자체 기한은 15초다. 엔진이 그보다 오래 붙잡으면 러너는 그 호출을 끊고 곧바로 쥔 이름으로 지우기를 부른다 — 그 뒤에 엔진이 만든 컨테이너와, 그 컨테이너를 만들며 엔진이 다시 만든 볼륨(러너가 마운트 설정에도 표지와 볼륨의 옵션(`DriverConfig`)을 실어 표지가 붙고 같은 옵션의 tmpfs 다)은 표지(`runner.owner` · `runner.created`)와 이름(`runner-`)으로 1분마다의 정리가 7분 뒤 지운다.
