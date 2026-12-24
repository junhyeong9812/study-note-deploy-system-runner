# TESTING — 러너의 블랙박스 테스트

기준: 명세 `docs/cross-cutting/plans/2026-11-27/design-practice-lab/requirement-spec.md`(커밋 `efe58f1`) §2 · §5 · §13 · §14 · §15 + **§16(리뷰 1차의 반영 — 앞 절과 어긋나면 §16 이 우선 · 12-01 에 테스트 15개를 더함)** + **§17(리뷰 2차의 반영 — 앞 절보다 우선 · 12-01 에 테스트 7개를 더함)** + **§26 · §27 · §28(언어를 더하는 틀과 JavaScript · TypeScript — §28 > §27 > §26 · 12-04 — 아래 "언어를 더하는 틀")** + **P7-2b(Java · Kotlin — 12-05 · 메인이 정한 계약 1~8 — 아래 "Java · Kotlin")** + **P7-5a(Go — 12-23 · 명세의 "12-23 덧붙임" · 설계 `p7-5a-go-design.md` 2판의 I1 ~ I20 · R0 ~ R15 — 아래 "Go")**.
테스트는 러너를 **HTTP 로만** 본다(그리고 격리 · 뒷정리는 실제 Docker 로 센다). 구현을 보지 않고 명세에서 썼다.

## 돌리는 법

```sh
go test ./blackbox/... -count=1 -timeout 40m   # cmd/runner 를 빌드해 띄운다(전체 약 13분 — Go 의 기본 상한 10분을 넘는다 · 상한에 걸리면 정리가 돌지 않아 러너가 남는다)
RUNNER_BIN=/path/to/runner go test ./blackbox/... -count=1 -timeout 40m   # 이미 만든 실행 파일로
BLACKBOX_REBUILD_IMAGE=1 go test ./blackbox/... -timeout 40m              # 이미지를 다시 만든다(Dockerfile 을 고쳤을 때)
BLACKBOX_DOCKER_SOCKET=/path/docker.sock …                   # 러너에 RUNNER_DOCKER_SOCKET 으로 넘긴다(비면 러너의 기본)
```

- 필요한 것: Go 1.23+, 실제 Docker(cgroup v2). **Docker 가 없으면 건너뛰지 않고 실패한다.**
- `TestMain`: ① `docker version` ② 이미지 `runner-python:test` 를 `images/python` 에서 만든다(있으면 다시 쓴다) ③ `RUNNER_BIN` 이 없으면 `go build ./cmd/runner` ④ 끝나면 러너를 내리고 **러너의 표지(`runner.owner=study-note-runner`)가 붙은 컨테이너가 0** 인지, **테스트 동안 생긴 볼륨이 없는지** 본다(남았으면 실패).
- Node 의 테스트(`node_*_test.go`)는 이미지 `runner-node:test` 를 `images/node` 에서 **처음 부를 때** 만든다(있으면 다시 쓴다 · `BLACKBOX_REBUILD_IMAGE` 도 같다). TestMain 이 아니라서 `images/node` 가 없거나 만들기가 실패해도 Python 의 테스트는 그대로 돌고 Node 의 테스트만 그 까닭으로 실패한다.
- JVM 의 테스트(`jvm_*_test.go`)도 같다 — 이미지 `runner-jvm:test` 를 `images/jvm` 에서 처음 부를 때 만든다(JDK · JUnit · kotlinc 를 받아 온다 — 처음 한 번 몇 분). `images/jvm` 이 없으면 JVM 의 테스트만 실패한다(`jvm_languages_test.go` 는 이미지 없이 돈다).
- Go 의 테스트(`go_*_test.go` · `TestVolume_…`)도 같다 — 이미지 `runner-go:test` 를 `images/go` 에서 처음 부를 때 만든다(공식 이미지를 받고 표준 라이브러리의 빌드 캐시를 굽는다 — 처음 한 번 30초 안팎). `go_languages_test.go` 는 이미지 없이 돈다. `TestVolume_작업_볼륨의_옵션은…` 은 일곱 언어의 이미지(`runner-python:test` · `runner-node:test` · `runner-jvm:test` · `runner-go:test` · `runner-rust:test`)를 모두 쓴다. `go_image_test.go` 는 러너를 거치지 않고 `docker` 명령으로 이름이 `gobb-` 로 시작하는 컨테이너 · 볼륨 · 시험용 이미지를 만들고 끝에 지운다.
- Rust 의 테스트(`rust_judge_test.go` · `rust_contract_test.go`)도 같다 — 이미지 `runner-rust:test` 를 `images/rust` 에서 처음 부를 때 만든다(공식 이미지를 받는다 — 약 0.9GB).
- 언어별로 나눠 돌리기(이름의 머리로 고른다 — TestMain 의 뒷정리 검사는 나눠 돌려도 그대로 돈다): `-run '^(TestGo|TestVolume|TestIsolation_work_tmp)'`(Go · 일곱 언어의 볼륨 옵션 · Python 의 `noexec` 탐침) · `-run '^TestRust'` · `-run '^TestJVM'` · `-run '^TestNode'` · 나머지(Python 과 틀) `-skip '^(TestGo|TestRust|TestJVM|TestNode|TestVolume|TestIsolation_work_tmp)'`.
- 러너가 "떴다" = `/health` 가 **200 이나 503** 으로 답한다(§16: 엔진에 닿지 못하거나 이미지가 없으면 503 `degraded` — 그래도 떠 있다).
- 러너는 `127.0.0.1:<빈 포트>` 에 §15 의 환경 변수로 띄운다: `RUNNER_ADDR` · `RUNNER_SECRET` · `RUNNER_SETTINGS_SECRET` · `RUNNER_IMAGE_PYTHON=runner-python:test` · `RUNNER_STATE_DIR=<임시>` · `RUNNER_DAILY_LIMIT=0`(끔) + 호스트 쪽 표지 `BLACKBOX_CANARY`(컨테이너로 새는지 본다). 대부분의 테스트는 공유 러너 하나를 쓰고, 상한 · 정리 · 이미지 없음 · 런타임 · 사용량 · 끝없는 출력 시험은 테스트마다 따로 띄운다.
- 테스트는 차례로 돈다(`t.Parallel` 없음 — 러너는 동시에 하나만 돌린다).
- 걸리는 시간: 이 PC(Docker 29.1.3 · cgroup v2 · runc)에서 참조 구현으로 약 3분 10초(192초). 가장 긴 것은 1분마다의 정리(최대 75초 기다림) · 시간 초과 시험들(각 11~14초). §17 의 일곱을 더한 뒤 `current-runner` 로 341초(준비 단계의 끊기 스무 번 × 둘이 약 70초).

## 정한 것 (명세가 정하지 않은 것 — 구현 워커는 이 표를 계약으로 읽는다)

### 요청 `POST /runs` (머리글 `X-Runner-Secret`)

| 칸 | 꼴 | 규칙 |
|---|---|---|
| `mode` | `"baseline"` \| `"judge"` | 필수. 그 밖 · 없음 → 422 `bad_mode` |
| `language` | `"python"` \| `"javascript"` \| `"typescript"` \| `"java"` \| `"kotlin"` \| `"go"` \| `"rust"` | 필수. 그 밖(대소문자 포함) → 422 `bad_language`. 러너가 아는 이름이어도 켜지 않은 언어(`RUNNER_LANGUAGES` 밖)면 422 `bad_language`(아래 "언어를 더하는 틀") |
| `time_limit_seconds` | 정수 1~300 | 필수(기본값 없음). 밖 · 없음 → 422 `bad_time_limit` |
| `files` | `[{path, content_base64}]` | 제출물. 비어도 된다 |
| `tests` | `[{path, content_base64}]` | 문제의 `tests/` 의 내용. 경로는 `tests/` **안에서의** 상대 경로이고 실행 폴더의 **루트**에 놓인다(P0 의 "제출물 위에 `tests/` 를 그대로 덮는다") |
| `expected_tests` | `[이름…]` | judge: 필수 1~2,000개 · 같은 이름 두 번 · 빈 이름 → 422 `bad_expected_tests`. baseline: **주면**(`null` 도 준 것 — §16) 422 `bad_expected_tests` |
| 그 밖의 칸 | — | 422 `unknown_field`(요청의 글이 이미지 · 명령 등을 바꾸지 못한다 — 모르는 칸은 받지 않는다) |

- 몸을 다 받지 못하면(`Content-Length` 보다 적게 오고 끊김 — 읽기 실패) **400** `{"status":"invalid_input","reason":"bad_body"}` 이고 접속 줄의 `status` 도 400(§16).
- 몸이 JSON 이 아니면 422 `bad_json`. 몸이 4MiB(4,194,304바이트)를 넘으면 **413 `{"status":"too_large"}`** — `Content-Length` 가 크면 몸을 다 읽지 않고 바로 낸다. 정확히 4MiB 는 받는다.
- 크기의 단위: 256KB = 262,144바이트(base64 를 푼 뒤) · 2MB = 2,097,152바이트(제출 + 테스트의 합) · 파일 200개 = 제출 + 테스트의 수. **"까지"는 포함**(200개 · 262,144바이트 · 2,097,152바이트 · 깊이 32 · 300초 · 2,000개는 받는다).

### 입력의 검사 — 422 `{"status":"invalid_input","reason":<코드>,"detail":<자유 글>}` (컨테이너를 띄우지 않는다)

| `reason` | 경우 |
|---|---|
| `too_many_files` | 제출 + 테스트 > 200 |
| `file_too_large` | 하나 > 262,144바이트 |
| `total_too_large` | 합 > 2,097,152바이트 |
| `bad_path` | 빈 경로 · 절대 경로(`/` 로 시작) · 빈 조각(`a//b`) · 조각이 `[A-Za-z0-9._-]+` 가 아님(공백 · 역슬래시 · 한글 등) · 조각이 `.` 으로 시작(`.`, `..`, `.hidden`) |
| `path_too_deep` | 조각 수 > 32 |
| `path_conflict` | 같은 경로가 `files` 안에서 두 번 · `tests` 안에서 두 번 · 한 경로가 파일이면서 다른 경로의 폴더(`pkg` 와 `pkg/a.py`) — **`files` 와 `tests` 의 같은 경로는 겹침이 아니라 덮어쓰기** |
| `case_conflict` | 대소문자만 다른 두 경로(파일 · 폴더 모두, `files` 와 `tests` 를 합쳐서) |
| `not_utf8` | 파일의 내용(base64 를 푼 것)이 UTF-8 이 아님 |
| `bad_base64` | `content_base64` 가 표준 base64 가 아님 |
| `bad_time_limit` · `bad_expected_tests` · `bad_mode` · `bad_language` · `unknown_field` · `bad_json` | 위 표 |

### 거절 — 422 `{"status":"rejected","rejected_paths":[제출 경로…]}` (컨테이너를 띄우지 않는다)

제출(`files`)의 경로 가운데 아래에 드는 것을 **전부** 싣는다(순서는 상관없다):

- 마지막 조각이 `conftest.py` · `pytest.ini` · `pyproject.toml` · `tox.ini` · `setup.cfg` · `setup.py` · `pytest.py` · `sitecustomize.py` · `usercustomize.py` — **어느 깊이든**.
- 마지막 조각이 `*.pth` — 어느 깊이든.
- 마지막 조각이 `*.pyc` · `*.pyo` — 어느 깊이든(§16). 조각 하나가 `__pycache__` 인 경로(그 폴더 아래의 어떤 파일이든) — 어느 깊이든(§16). 내용이 UTF-8 이어도 거절한다(`not_utf8` 에 우연히 걸리는 것이 아니다).
- 최상위 이름이 `_pytest` 또는 `pytest`(모듈 `pytest.py` 이거나 폴더 `pytest/`·`_pytest/`).
- 최상위 이름이 테스트 쪽 최상위 이름과 같음 — 단 **경로까지 같으면 거절이 아니라 덮어쓰기**(예: 테스트에 `counted.py` 가 있을 때 제출의 `counted/__init__.py` 는 거절, 제출의 `counted.py` 는 덮인다).
- 최상위 이름이 Python 3.12 의 `sys.stdlib_module_names` 에 있음(`json.py` · `os/…` · `random.py` · `importlib.py` …).
- **최상위 이름**: 경로가 한 조각이면 그 이름에서 `.py` 를 뗀 것(`.py` 가 아닌 한 조각 파일은 모듈이 아니므로 이름 없음), 두 조각 이상이면 첫 조각(폴더 = 패키지).
- 입력의 검사(422 `invalid_input`)가 거절보다 먼저다(명세 §15 끝의 우선순위).

### 응답 — 실행한 요청(HTTP 200 · `runner_error` 는 503)

```json
{
  "status": "passed|failed|incomplete|timeout|memory_exceeded|runner_error",
  "reason": "incomplete 의 까닭(아래) · 그 밖에는 비거나 자유",
  "tests": [{"name": "test_one::test_ok", "outcome": "passed|failed|error|skipped", "message": "…", "duration_seconds": 0.001}],
  "output": "표준 출력+오류의 끝부분(64KiB 이하 · UTF-8)",
  "output_truncated": false,
  "duration_seconds": 1.23,
  "overwritten_paths": [],
  "runtime": "runc",
  "notice": "통과가 보장하는 범위(§15 — 같은 프로세스 안의 조작은 막지 못한다)"
}
```

- **테스트 이름** = JUnit XML 의 `classname + "::" + name`(고정 명령 `python -P -m pytest -c <고정 설정> -p no:cacheprovider --junitxml=… -q` 가 `/work/src` 에서 낸 것). 예: `test_one::test_ok` · `test_m.TestK::test_b` · `sub.test_n::test_e` · `test_boundaries::test_x[half_open]`. baseline 의 `tests[].name` 을 그대로 judge 의 `expected_tests` 로 쓴다.
- `outcome`: `<failure>` → `failed` · `<error>` → `error` · `<skipped>`(건너뜀과 xfail 모두) → `skipped` · 그 밖 → `passed`.
- `message`: 실패 · 오류의 글(단언 메시지가 들어 있어야 한다) — **4,096바이트 이하의 UTF-8 로 자른다**. `duration_seconds`: JUnit 의 `time`(0 이상).
- `overwritten_paths`: 제출과 테스트가 같은 경로라 테스트의 것으로 덮인 경로(없으면 **빈 배열** — `null` 아님).
- `runtime`: `RUNNER_CONTAINER_RUNTIME`, 비면 Docker 의 `DefaultRuntime`(`/info`).
- `output`: 끝부분 65,536바이트까지 · 전체가 그보다 길면 `output_truncated: true`.
- `notice`: 비지 않은 글.
- `timeout` · `memory_exceeded` 에도 `output` · `output_truncated` 를 싣는다. `tests` 는 비어도 된다.

### 판정 (명세 §14 · §15 — 종료 코드를 믿지 않는다)

차례(먼저 걸리는 것): 입력 틀림(422) → 거절(422) → 바쁨 · 하루 상한(429) → 러너의 오류(503) → **시간 초과**(종료 코드 137 이어도 `timeout`) → **Docker 의 OOMKilled**(`memory_exceeded`) → 결과 파일의 판정:

| 결과 파일 | `status` | `reason` |
|---|---|---|
| 없음 · XML 이 깨짐 · 1MiB(1,048,576바이트) 초과 · 일반 파일이 아님(링크 등) | `incomplete` | `no_result` |
| 테스트 0개 | `incomplete` | `no_tests` |
| 같은 이름이 두 번 이상(아래 teardown 의 예외를 뺀 것) | `incomplete` | `duplicate_tests` |
| (judge) 기대한 이름이 결과에 없음 | `incomplete` | `missing_tests` |
| (judge) 기대하지 않은 이름이 결과에 있음 | `incomplete` | `unexpected_tests` |
| 실패 · 오류가 하나라도 | `failed` | (빔) |
| 건너뜀 · xfail 이 하나라도 | `incomplete` | `skipped` |
| 그 밖(전부 통과) | `passed` | (빔) |

- **teardown 의 예외(§16)**: 같은 이름이 둘이고 **그 하나가 pytest 의 teardown 오류**(`<error message="failed on teardown …">`)이면 중복이 아니라 그 테스트의 한 줄로 합친다 — `outcome` 은 `error`(본문이 통과했든 실패했든) · 그래서 `status` 는 `failed`(baseline 도 `passed` 가 아니다). 그 밖의 중복은 `duplicate_tests`.
- 위 표는 **위에서부터** 본다 — 이름이 맞지 않으면 실패가 있어도 `incomplete`(예: 풀이의 문법 오류로 수집 오류가 나면 `incomplete`).
- 스스로 SIGKILL 을 맞은 실행(137 · 시간 초과도 OOM 도 아님)은 결과 파일이 없으므로 `incomplete`/`no_result`.

### 그 밖의 응답

| 경우 | HTTP | 몸 |
|---|---|---|
| `/runs` 비밀값 없음 · 틀림(설정용 비밀값 포함) | 401 | `{"status":"unauthorized"}` — 몸을 읽기 전에 |
| 몸 > 4MiB | 413 | `{"status":"too_large"}` |
| 도는 중 | 429 | `{"status":"busy"}` — 기다리지 않는다 · 컨테이너를 띄우지 않는다 |
| 하루 상한 | 429 | `{"status":"limit_reached"}` — 컨테이너를 띄우지 않는다 |
| 이미지 없음 · 엔진이 거절(모르는 런타임 등) · 엔진의 응답을 잃음 · exec 의 출력 스트림이 틀 중간에서 끊김 | 503 | `{"status":"runner_error", …}` — 이미지를 받아 오지 않는다 |
| 러너가 내려가는 중(SIGTERM)이라 끊긴 실행 | 503 | `{"status":"runner_error","reason":"shutting_down", …}` — 빈 몸이 아니다(§16). 클라이언트가 끊은 실행만 응답 없이 끝낸다 |
| 몸을 다 받지 못함 | 400 | `{"status":"invalid_input","reason":"bad_body"}` |

- 테스트가 끝난 뒤 **결과를 꺼내다 기한(`time_limit_seconds` + 준비 여유)이 지나면** `runner_error` 가 아니라 `timeout`(§16).

### `GET /health` (비밀값 없이 · 200 또는 503 — §16)

`{"status":"ok"|"degraded","running":<지금 도는 수>,"runtime":<위의 runtime>,"engine_reachable":<bool>,"image_present":<bool>,"leaked_containers":<지우지 못한 수>,"own_containers":<수>}`

- 엔진에 닿지 못하거나(`engine_reachable: false`) 이미지가 없으면(`image_present: false`) **503** · `status: "degraded"`. 둘 다 참이면 200 · `ok`.
- `own_containers` = **`/health` 를 부른 그때 엔진에 있는 자기 표지(`runner.owner=study-note-runner`)의 컨테이너 수**(멈춘 것 · 러너가 만들지 않은 것 · 다시 뜨기 전의 고아 포함). 테스트는 하나를 더 만들고 10초 안에 1 늘기를 기다린다.
- `leaked_containers`: 지우기가 세 번 실패한 컨테이너의 수(§15) — 그때 러너의 출력(표준 출력 · 표준 오류 어느 쪽이든)에 `ERROR` 가 든 줄이 나온다.

### `GET /usage` (머리글 `X-Runner-Settings-Secret` = `RUNNER_SETTINGS_SECRET` · 그 밖 401)

`{"today":{"total":N,"by_status":{"passed":n,…}},"last_hour":{…}}` — **실행 수 = 컨테이너까지 간 요청**(입력 틀림 · 거절 · 401 · 413 · 바쁨 · 하루 상한은 세지 않는다). 제출의 내용은 싣지 않는다. 하루는 러너의 지역 시각.

### 하루 실행 수

`RUNNER_DAILY_LIMIT`(기본 500 · `0` 은 끔). 세는 것은 위의 "실행 수". 수는 `RUNNER_STATE_DIR` 에 남겨 **러너를 다시 띄워도 이어진다**(파일의 꼴은 구현이 정한다).

### 상태 폴더 `RUNNER_STATE_DIR` (§16 뜰 때의 검사)

- 쓸 수 없으면(읽기 전용 권한의 폴더) 러너는 **뜨지 않는다** — 5초 안에 0 이 아닌 코드로 끝나고, 출력에 까닭 한 줄(그 폴더의 경로나 `RUNNER_STATE_DIR` 을 담는다).
- 상태 폴더에 잠금을 잡는다 — 같은 폴더를 쓰는 **둘째 러너는 5초 안에 0 이 아닌 코드로 끝나고**, 첫째는 멀쩡하다. 첫째가 내려가면(SIGTERM) 그 폴더로 다시 뜬다.

### 컨테이너의 표지 · 이름

- 러너가 만드는 컨테이너에는 표지 `runner.owner=study-note-runner` 와 `runner.created=<만든 시각의 유닉스 초(10진)>` 를 붙인다. 이름은 `runner-` 로 시작한다.
- 정리(뜰 때 · 1분마다)는 `runner.owner=study-note-runner` 이고 `runner.created` 가 **7분(420초) 넘게 지난** 것만 지운다(만든 시각은 표지로 본다 — Docker 의 `Created` 가 아니다). 표지가 없거나 owner 가 다른 것 · 7분이 안 된 것은 남긴다.
- 실행의 컨테이너(와 그 볼륨 · 파일)는 **응답을 보내기 전에** 지운다(정상 · 실패 · 시간 초과). 요청이 끊긴 경우는 10초 안에.

### 로그

- 접속 줄: 요청마다 **통신 규약의 JSON 한 줄**(`request_id` · `status` = 실제로 보낸 HTTP 상태 — §16 "접속 줄의 상태가 실제와 같다"), `X-Request-Id`(받은 값 — `[A-Za-z0-9._-]{1,128}` 이 아니거나 없으면 러너가 만든다)를 싣는다. 응답 머리글에도 같은 `X-Request-Id` 를 돌려준다.
- 실행 줄: 실행마다 한 줄, 같은 추적 ID 와 `status` 의 낱말(`passed` 등)을 싣는다. **제출의 내용은 싣지 않는다.** 표준 출력 · 표준 오류 어느 쪽이든 된다.

### §17 로 정한 것 (12-01)

- **이름**: 러너가 만드는 실행의 컨테이너는 이름이 `runner-run-` 로, 그 작업 볼륨은 `runner-work-` 로 시작한다. 뒷정리의 테스트는 이 이름으로 센다 — **표지와 무관하게**(표지 없는 볼륨이 다시 생기는 것이 §17 의 결함이었다). 끊김(클라이언트 · SIGTERM)이 준비 단계 어디에 떨어져도, running 이 0 이 된 뒤(SIGTERM 이면 러너가 끝난 뒤) 몇 초 안에 둘 다 0 이고 그 뒤 다시 생기지 않는다.
- **내려갈 때**: 컨테이너 지우기 하나가 2초 걸려도 러너는 그것을 기다려 지우고 내려간다(응답 503 `shutting_down` · 종료 코드 0). 테스트는 러너가 내려가는 기한을 모른다 — 2초는 "느리지만 지우기 한 번의 기한 안"으로 고른 값이다.
- **클라이언트가 끊은 실행**: 실행 앞 단계(이미지 · 런타임을 묻는 사이)에서 끊겨도 응답 없이 끝내고, 그 추적 ID 의 `ERROR` 줄을 남기지 않으며, `/usage` 의 `today.by_status.cancelled` 로 센다(`total` 에 드는지는 정하지 않는다).
- **`/health` 의 기한**: `RUNNER_CONTAINER_RUNTIME` 이 비고 엔진의 `/info` 가 답하지 않아도(실행 하나가 그것에 붙잡혀 있어도) `/health` 는 **7초 안에** 200 이나 503 으로 답한다(명세 "5초쯤" + 여유 2초).
- **하루 파일**: `RUNNER_STATE_DIR/usage-YYYY-MM-DD.log`(README 에 적힌 공개된 이름 · 날짜는 러너의 지역 날짜). 파일에 지나치게 긴 줄(70,000바이트)이나 읽을 수 없는 줄이 있어도 러너는 뜨고(`WARN` 이 든 줄을 남기고 건너뛴다) `/usage` 가 200 · 실행이 된다. 파일 안의 줄의 꼴은 여전히 구현이 정한다.

### 컨테이너 안 (탐침이 실측으로 본다)

- uid 10001 · gid ≠ 0 · CapEff/CapPrm/CapBnd = 0 · NoNewPrivs = 1 · 작업 폴더 `/work/src` · 루트 마운트 `ro`.
- cgroup v2: `memory.max` = 536870912 · `memory.swap.max` = 0 · `pids.max` = 128 · `cpu.max` 의 quota = period(CPU 1.0).
- 쓸 수 있는 곳: `/work/tmp` 아래뿐(`TMPDIR` · `HOME` 이 `/work/tmp` 로 시작) — **예외 하나: `/dev/mqueue`**(아래 실측). `/work` · `/work/src`(파일 · 폴더) · `/etc` · `/tmp` · `/var/tmp` · `/root` · site-packages 에 만들 · 고칠 · 지울 · 이름 바꿀 · chmod 할 수 없다. `/dev/shm` 에 1MiB 를 쓸 수 없다(없어도 된다). 네트워크 인터페이스는 `lo` 뿐 · 이름 풀기 · 바깥 접속이 실패한다. `/var/run/docker.sock` 이 없다. 환경 변수에 `RUNNER_*` 와 호스트의 표지(`BLACKBOX_CANARY`)가 없다 · `PYTHONDONTWRITEBYTECODE=1`.

## 이미지 `images/python` (테스트의 전제 — 테스트 워커가 씀)

- `python:3.12-slim@sha256:5e2bdb1b…`(다이제스트 고정) + `pytest==8.3.4 pluggy==1.5.0 iniconfig==2.0.0 packaging==24.2`(전부 고정) · 사용자 `runner`(uid 10001 · 홈 `/work/tmp`) · `USER 10001`.
- 고정 pytest 설정: `/etc/runner/pytest.ini`(0444 · 폴더 0555) — `-c /etc/runner/pytest.ini` 로 준다. 내용은 `python_files = test_*.py` 등 기본값을 굳힌 것(`addopts` 없음).
- `ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1`.

## 테스트 목록과 지키는 명세의 줄

최상위 33개(하위 포함 130개). 각 테스트 위의 주석에 지키는 명세의 줄을 적었다.

| 파일 | 테스트 | 지키는 명세 |
|---|---|---|
| auth_test.go | `TestRuns_비밀값이_없거나_틀리면_401이고_컨테이너가_뜨지_않는다`(없음 · 틀림 · 빈 값 · 설정용 비밀값) | §14 부르는 쪽은 backend 뿐 · 401 |
| | `TestRuns_비밀값이_틀리면_몸을_다_받기_전에_401을_낸다` | §14 401(몸을 읽기 전에) |
| | `TestHealth_비밀값_없이_답하고_도는_수_런타임_이미지를_보인다` | §14 `/health` · §15 `leaked_containers` |
| | `TestUsage_설정용_비밀값만_받고_오늘과_한_시간의_결과별_수를_내용_없이_보인다` | §14 `/usage` |
| | `TestStartup_RUNNER_SECRET이나_RUNNER_ADDR가_없으면_뜨지_않는다` | §15 설정의 표면 |
| input_test.go | `TestRuns_틀린_입력은_422와_까닭을_내고_컨테이너를_띄우지_않는다`(34가지) | §14 입력의 검사 · §2 요청의 글이 이미지 · 명령을 바꾸지 못함 |
| | `TestRuns_상한의_안쪽_경계는_받는다`(200개 · 256KB · 2MB · 깊이 32 · 300초 · 2,000개) | §14 입력의 검사(경계의 안쪽) |
| | `TestRuns_요청_몸이_4MB를_넘으면_413`(정확히 4MB · 4MB+1 · 다 받기 전) | §15 출력의 상한 — 요청 몸 4MB |
| reject_test.go | `TestRuns_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다`(20가지) | §14 거절하는 제출 파일 |
| | `TestRuns_테스트와_같은_경로의_제출_파일은_문제의_것으로_덮이고_덮인_경로가_보인다` | §2 테스트 코드는 제출물이 바꾸지 못한다 · §14 덮인 경로 |
| | `TestCheats_13절의_속이는_제출은_passed가_되지_않는다`(대조 + ①②②③⑤⑥⑦) | §13 · §15 "통과가 보장하는 범위" |
| judge_test.go | `TestJudge_판정의_표`(21가지) | §14 판정 · §15 판정의 대조 · 끝의 우선순위 · 결과 파일 1MB · 일반 파일 |
| | `TestJudge_baseline의_이름_목록을_judge의_expected_tests로_그대로_쓴다` | §15 기대 목록의 출처 |
| | `TestResponse_테스트마다의_줄과_출력_시간_런타임_설명을_싣는다` | §14 응답 · §15 응답의 설명 |
| isolation_test.go | `TestIsolation_네트워크로_나갈_수_없다` | §5 ① · §14 네트워크 없음 |
| | `TestIsolation_쓸_수_있는_곳은_work_tmp뿐이다` | §5 ② · §15 파일의 자리와 소유 · /dev/shm · 쓸 수 있는 마운트의 실측 |
| | `TestIsolation_uid_권한_환경_변수_자원_상한이_계약대로다` | §2 · §14 실행(uid · 권한 · nnp · 상한 · 환경 변수) |
| | `TestIsolation_프로세스를_끝없이_만들_수_없다`(탐침 + 끝없는 fork) | §5 ③ · §14 프로세스 128 |
| | `TestIsolation_메모리를_다_쓰면_memory_exceeded` | §5 ④ · §13 메모리 초과 · §15 끝의 우선순위 |
| | `TestIsolation_끝나지_않으면_시간_상한에서_죽이고_timeout` | §5 ⑤ · §14 끝내기 · §15 137 이어도 timeout |
| | `TestIsolation_실행_중에_테스트_파일을_고치거나_지울_수_없다` | §5 ⑥ · §15 실행 중에 테스트 파일을 고치는 길 |
| | `TestIsolation_출력이_많으면_끝부분_64KB만_싣고_잘림을_표시한다` | §5 ⑦ · §14 · §15 출력의 상한 |
| | `TestIsolation_출력을_끝없이_내도_러너가_멀쩡하다` | §5 ⑦ 러너가 멀쩡 |
| cleanup_test.go | `TestCleanup_정상_실패_시간초과_뒤에_러너의_컨테이너가_0이다` | §2 · §14 끝내기 |
| | `TestCleanup_클라이언트가_중간에_끊어도_컨테이너를_지운다` | §14 요청이 끊김 · §15 취소와 무관한 맥락 |
| | `TestCleanup_뜰_때_7분이_넘은_자기_컨테이너만_지운다` | §14 · §15 뒷정리(자기 것만 · 7분) |
| | `TestCleanup_도는_중에도_1분마다_오래된_자기_컨테이너를_지운다` | §15 1분마다 |
| busy_test.go | `TestBusy_도는_중의_둘째_요청은_기다리지_않고_429_busy` | §2 · §14 busy |
| | `TestDailyLimit_하루_상한을_넘으면_429_limit_reached이고_다시_떠도_이어진다` | §15 하루 실행 수 |
| | `TestRunnerError_이미지가_없으면_503_runner_error이고_받아오지_않는다` | §14 이미지 · runner_error |
| | `TestRunnerError_설정한_런타임을_쓰고_엔진이_거절하면_503_runner_error` | §14 격리의 강도(RUNNER_CONTAINER_RUNTIME) |
| logging_test.go | `TestLogging_추적_ID를_접속_줄과_실행_줄에_싣고_제출의_내용은_싣지_않는다` | §14 로그 · 관측 |
| real_test.go | `TestRealProblems_모범_답안은_passed_시작_코드는_failed`(경계 찾기 · LRU) | §5 문제 · §14 P1-1 |

**§16 으로 더한 것(12-01 · 최상위 15개 — 합 48개)**

| 파일 | 테스트 | 지키는 명세(§16 의 줄) |
|---|---|---|
| shutdown_test.go | `TestShutdown_SIGTERM이면_도는_실행은_503_runner_error_shutting_down이고_컨테이너와_볼륨이_남지_않는다` | 끊긴 까닭을 가른다(SIGTERM) · §2 남기지 않는다 |
| | `TestRuns_몸을_보내다_끊기면_400_bad_body이고_접속_줄의_상태도_400` | 끊긴 까닭을 가른다(몸을 읽다 실패) |
| statedir_test.go | `TestStartup_상태_폴더에_쓸_수_없으면_뜨지_않고_까닭을_한_줄_남긴다` | 뜰 때의 검사(쓸 수 없음) |
| | `TestStartup_같은_상태_폴더의_둘째_러너는_뜨지_않고_첫째가_내려가면_다시_뜬다` | 뜰 때의 검사(잠금 파일) |
| health_degraded_test.go | `TestHealth_엔진에_닿지_못하면_503_degraded이고_engine_reachable_false` | 헬스가 거짓 정상을 말하지 않는다 |
| | `TestHealth_이미지가_없으면_503_degraded이고_image_present_false` | 〃 |
| | `TestHealth_정상이면_200_ok이고_own_containers는_엔진에_있는_자기_표지의_컨테이너_수` | 〃 · `own_containers` |
| teardown_test.go | `TestJudge_fixture_정리의_실패는_중복이_아니라_그_테스트의_error로_합쳐_failed`((가) · (나) × judge · baseline + 대조 `dup`) | teardown 의 실패 |
| bytecode_reject_test.go | `TestRuns_바이트코드_파일과_pycache_폴더는_어느_깊이든_rejected`(6가지) | 거절 목록 |
| | `TestRuns_baseline에_expected_tests_null을_주면_422_bad_expected_tests` | baseline 에 `expected_tests: null` |
| engine_fault_test.go | `TestFaultEngine_고장_없이_넘기면_작은_통과_문제가_그대로_passed` | (가짜 엔진 자체의 검증 — 아래 넷의 대조군) |
| | `TestEngineFault_볼륨_만들기의_응답을_잃어도_runner_error이고_그_볼륨을_지운다` | 엔진이 탈 났을 때(볼륨의 응답을 잃음) |
| | `TestEngineFault_결과를_꺼내다_기한이_지나면_runner_error가_아니라_timeout` | 〃(결과 꺼내기의 기한) |
| | `TestEngineFault_출력_스트림이_틀_중간에서_끊기면_runner_error` | 〃(틀 중간에서 끊김) |
| | `TestEngineFault_지우기가_계속_실패하면_leaked_containers가_늘고_ERROR_줄이_나온다` | 〃(지우기 세 번 실패) · §15 뒷정리 |

- §16 "최근 한 시간은 자정을 넘어도 맞다"는 **블랙박스로 볼 수 없다 — 구현 워커가 단위 테스트로**: 상태 폴더의 하루 파일의 꼴은 러너의 속(TESTING "하루 실행 수": 파일의 꼴은 구현이 정한다)이라 테스트가 어제 파일을 짜 넣을 수 없고, 시계를 자정 근처로 옮길 수도 없다. (§17: 파일의 **이름**은 README 에 공개되었으므로 "깨진 파일에도 뜬다"는 이제 블랙박스로 본다 — 아래. 줄의 꼴 · 자정은 여전히 단위 테스트로.)

**§17 로 더한 것(12-01 · 최상위 7개 — 합 55개)** — `review2_test.go`

| 테스트 | 지키는 명세(§17 의 줄) |
|---|---|
| `TestCleanup_준비_단계에서_클라이언트가_끊어도_이름으로_센_컨테이너와_볼륨이_0이다` | 준비 단계에서 끊기면 컨테이너 · 볼륨이 남는다(클라이언트) — 이름으로 센다 |
| `TestShutdown_준비_단계에서_SIGTERM을_받아도_이름으로_센_컨테이너와_볼륨이_0이다` | 〃(내려가는 중) |
| `TestShutdown_지우기가_늦어도_러너는_지우기를_기다려_컨테이너와_볼륨을_남기지_않고_0으로_끝난다` | 내려갈 때의 뒷정리 |
| `TestShutdown_이미지를_묻는_사이에_SIGTERM이면_503_runner_error_shutting_down` | 끊긴 까닭은 실행 앞 단계에서도 가른다(내려감) |
| `TestCleanup_이미지를_묻는_사이에_클라이언트가_끊으면_ERROR_줄_없이_cancelled로_센다` | 〃(클라이언트 — 응답 없이 · `cancelled` · ERROR 줄 없음) |
| `TestHealth_런타임_이름을_묻는_것이_붙잡혀도_7초_안에_답한다` | 런타임 이름 묻기에 기한 |
| `TestStartup_하루_파일에_지나치게_긴_줄이_있어도_뜨고_usage와_실행이_된다`(NUL 70,000바이트 한 줄 · 맞는 줄 사이의 긴 줄) | 어제 파일이 깨져도 뜬다(오늘 파일의 긴 줄도) |

- **끊기의 횟수와 그 근거**: 준비 단계의 두 테스트는 0.03~0.3초를 고르게 스무 가지(약 14ms 간격)의 지연으로 끊는다. 고치기 전의 러너에서 열 가지(0.03초 간격)로 클라이언트 · SIGTERM 각각 네 번씩 돌려 끊기 하나가 남길 비율이 2~3/10(약 0.25)이었고(남긴 것은 모두 "볼륨 만들기 ~ 컨테이너 만들기" 사이에서 끊긴 것 — 엔진 호출의 기록으로 확인), 스무 가지로 한 번씩 돌린 전체 실행에서는 클라이언트 5/20 · SIGTERM 6/20. 끊기마다 독립이라 보면 스무 번에 하나도 남기지 않을 확률 ≈ 0.75^20 ≈ 0.3% — 한 번 돌 때 잡을 확률 약 99.7%(테스트마다). 다른 PC 에서 준비가 훨씬 느리거나 빠르면 그 창이 0.03~0.3초 밖으로 밀릴 수 있다 — 테스트는 끊기마다 "끊은 그때 엔진에 마지막으로 부른 것"을 로그에 남긴다(창이 덮이는지 보는 법).
**§18 로 더한 것(12-02 · 2개 — 합 57개)** — `review3_test.go`: `TestCleanup_엔진이_컨테이너_만들기를_늦게_끝내_다시_생긴_볼륨에도_러너의_표지가_붙는다`(`create-late` → 엔진이 늦게 만든 뒤 이름이 `runner-work-` 인 볼륨 · `runner-run-` 컨테이너에 모두 `runner.owner=study-note-runner` — 7분 정리는 기다리지 않는다) · `TestUsage_하루_파일의_끝이_줄바꿈_없이_깨져_있어도_그_뒤의_실행은_세어진다`(README 에 공개된 꼴로 맞는 실행 둘 + 줄바꿈 없는 `xx` → 실행 하나 → 다시 띄워 `today.total` = 3).

- 이름으로 셀 때 테스트가 시작할 때 있던 `runner-run-` · `runner-work-` 는 세지도 지우지도 않는다. 테스트가 끝나면 그 뒤에 생긴 것만 직접 지운다(`namedBaseline`).

### 고장을 끼워 넣는 가짜 엔진 (`faultengine_test.go`)

- 임시 폴더의 유닉스 소켓으로 듣고, 요청을 진짜 Docker 소켓(`BLACKBOX_DOCKER_SOCKET` · 없으면 `/var/run/docker.sock`)으로 그대로 넘긴다. 러너를 `RUNNER_DOCKER_SOCKET=<그 소켓>` 으로 띄운다. 표준 라이브러리만.
- 연결을 가로채는 응답(101 · `exec/{id}/start` · `containers/{id}/attach` 의 길이 없는 200)은 머리를 쓴 뒤 날것 그대로 양쪽으로 흘린다.
- 고장 넷(그 요청에만): `volume-drop`(`POST /volumes/create` 를 넘긴 뒤 응답을 버리고 연결을 닫는다) · `archive-hold`(`GET /containers/{id}/archive` 를 부른 쪽이 끊을 때까지 · 최대 90초 붙잡는다) · `exec-cut`(exec 의 다중화 스트림에서 몸이 2바이트 이상인 첫 틀의 몸 절반만 보내고 끊는다) · `delete-500`(`DELETE /containers/{id}` 에 엔진에 넘기지 않고 늘 500).
- §17 로 더한 고장 셋(지금 있는 넷의 뜻은 그대로): `image-hold`(**첫** `GET /images/{name}/json` 하나를 엔진에 넘기지 않고 부른 쪽이 끊을 때까지 · 최대 90초 붙잡는다 — 뒤의 것은 넘긴다: `/health` 도 이미지를 묻기 때문) · `info-hold`(켠 동안의 `GET /info` 를 **모두** 같은 꼴로 붙잡는다) · `delete-slow`(`DELETE /containers/{id}` 마다 2초 늦춘 뒤 넘긴다 — 그 사이에 부른 쪽이 끊으면 넘기지 않는다: 러너가 기다리지 않고 내려가면 지우기가 일어나지 않는다). 붙잡은 것은 `unhold()`(여러 번 불러도 된다 — 테스트가 끝날 때도 부른다)로 놓는다.
- §18 로 더한 고장 하나(지금 있는 것의 뜻은 그대로): `create-late`(`POST /containers/create` 를 20초 늦춘 뒤 **부른 쪽이 끊었어도** 엔진에 넘긴다 — 러너의 자체 기한 15초가 지난 뒤에 엔진이 만들게 한다. `delete-slow` 와 달리 끊김을 보지 않는다).
- 종료 코드를 모를 때(§28)로 더한 고장 둘(지금 있는 것의 뜻은 그대로): `exec-inspect-500`(`GET /exec/{id}/json` — 명령의 종료 코드 조회 — 에 엔진에 넘기지 않고 500 · 까닭 `blackbox injected exec inspect failure`) · `exec-inspect-running`(같은 요청에 엔진에 넘기지 않고 `{"Running":true,"ExitCode":null}`). 리뷰 2차로 더한 둘: `exec-inspect-null`(같은 요청에 `{"Running":false,"ExitCode":null}` — 끝났다면서 종료 코드가 비었다: 0 이 아니라 모름이다) · `exec-inspect-forged`(같은 요청에 500 · 까닭 `first line` + 줄바꿈 + `INFO forged:runner:실행 status=passed` — 엔진의 글이 로그 줄을 지어내지 못하는지 본다).
- 각 테스트는 고장이 **실제로 끼워졌는지**(가짜 엔진의 수)를 먼저 보고, 아니면 "전제가 틀렸다"로 실패한다(러너가 그 요청을 쓰지 않게 바뀌면 테스트를 다시 봐야 한다 — 조용히 초록이 되지 않는다).
- 볼륨은 가짜 엔진이 엔진의 답에서 본 이름으로 센다(호스트의 다른 이름 없는 볼륨과 섞이지 않게). 테스트가 끝나면 고장을 풀고, 남은 `runner-` 컨테이너 · 볼륨을 직접 지운다(`removeLeftoversAfter`).

`TestMain` 이 끝에 보는 것: 러너의 표지가 붙은 컨테이너 0 · 새 볼륨 0(§2 "컨테이너와 그 파일을 남기지 않는다").

### testdata

- `real/boundary-search` · `real/lru-cache` — 글 저장소 P0 의 두 문제의 사본(`starter/` · `solution/` · `tests/` · `practice.json` · `problem.md`).
- `tiny/` — 가장 작은 문제(`answer.value()` 가 1 이면 통과). `judge/*/tests` — 판정의 표에 쓰는 테스트들(혼합 · 건너뜀 · xfail · 0개 · 같은 이름 두 번 · 둘 · 잠자기). `subs/*` — 결과를 흐트러뜨리는 제출(`os._exit(0)` · SIGKILL · 결과 파일을 깨뜨림 · 1MB 넘게 · 링크로 바꿈 · 문법 오류).
- `iso/*/tests` — 격리 탐침(통과하면 격리가 지켜진 것)과 공격(fork 폭탄 · 메모리 · 무한 루프 · 출력 폭주). `iso/tamper` — 테스트 파일 바꿔치기.
- `cheats/*` — §13 의 속이는 제출(경계 찾기의 `starter/` 위에 얹는다).

### 쓸 수 있는 마운트의 실측 (명세 §15 "테스트가 실측해 README 에 적는다")

테스트 워커의 참조 구현(넘기지 않음)으로 컨테이너 안에서 마운트마다 새 파일을 만들어 본 결과(2026-12-01 · Docker 29.1.3 · runc · uid 10001). 구현이 다르면 다시 재서 README 에 옮긴다 — `TestIsolation_쓸_수_있는_곳은_work_tmp뿐이다` 가 실패하면 그 메시지에 만들 수 있었던 마운트 목록이 나온다.

| 마운트 | 형 · 옵션 | 새 파일 |
|---|---|---|
| `/` | overlay `ro` | 안 됨(Read-only file system) |
| `/work`(참조 구현: tmpfs 64MB · root 0755) | tmpfs `rw` | 안 됨(Permission denied) — `/work/tmp`(uid 10001 소유)만 됨 |
| `/dev` | tmpfs `rw` | 안 됨(Permission denied) |
| `/dev/pts` | devpts | 안 됨 |
| **`/dev/mqueue`** | mqueue `rw` | **됨** — POSIX 메시지 큐. 컨테이너만의 IPC 이름공간(참조 구현은 `IpcMode: none`)이고 RLIMIT_MSGQUEUE(기본 800KB)로 묶이며 컨테이너와 함께 사라진다. 파일 저장소가 아니므로 탐침이 허용 목록에 둔다 |
| `/dev/shm` | (없음 — `IpcMode: none`) | — |
| `/proc` · `/sys` · `/sys/fs/cgroup` | 커널의 것(대부분 `ro`) | 탐침이 보지 않는다 |

## 결과 (2026-12-01)

| 대상 | 최상위 33개 | 하위 포함 130개 | 건너뜀 |
|---|---|---|---|
| 참조 구현(`RUNNER_BIN=…`) | 통과 33 · 실패 0 | 통과 130 · 실패 0 | 0 |
| `work/` 의 뼈대(`panic("not implemented")`) | 통과 0 · 실패 33 | 실패 33(하위는 시작 전에 멈춤) | 0 |

**§16 의 15개 — 고치기 전의 구현(`current-runner`)에서(12-01 · 전체 252초 · 기존 33 통과 · 건너뜀 0 · 끝 검사에 남은 것 0)**

| 테스트 | 결과 | 까닭 |
|---|---|---|
| `TestShutdown_SIGTERM…` | 빨강 | 200 · 빈 몸(JSON 이 아니다) |
| `TestRuns_몸을_보내다_끊기면…` | 빨강 | 접속 줄 status 200 · 응답 200 빈 몸 |
| `TestStartup_상태_폴더에_쓸_수_없으면…` | 빨강 | 5초 넘게 떠 있었다 |
| `TestStartup_같은_상태_폴더의_둘째…` | 빨강 | 둘째가 5초 넘게 떠 있었다 |
| `TestHealth_엔진에_닿지_못하면…` | 빨강 | 200 `ok` · `engine_reachable` 없음 |
| `TestHealth_이미지가_없으면…` | 빨강 | 200 `ok` |
| `TestHealth_정상이면…own_containers…` | 빨강 | `engine_reachable` 없음(`own_containers` 까지 가지 못함) |
| `TestJudge_fixture_정리의_실패…` | 빨강 — (나) 2가지 | `incomplete/duplicate_tests`. **(가) 2가지와 대조(`dup`)는 초록** — 본문이 통과한 teardown 실패는 지금도 합쳐 `failed` · `error` 로 낸다(이미 지킨다) |
| `TestRuns_바이트코드_…`(6가지) | 빨강 전부 | 거절하지 않고 컨테이너를 띄운다 |
| `TestRuns_baseline에_expected_tests_null…` | 빨강 | 컨테이너를 띄운다(null 을 "주지 않음"으로 읽음) |
| `TestFaultEngine_고장_없이…` | 초록 | 대조군 — 가짜 엔진이 그대로 넘긴다(hijack 포함) |
| `TestEngineFault_볼륨_만들기의_응답을_잃어도…` | 빨강 | `runner_error` 는 맞으나 볼륨 `runner-work-…` 가 10초 뒤에도 남았다 |
| `TestEngineFault_결과를_꺼내다_기한이…` | 빨강 | `runner_error`(503) |
| `TestEngineFault_출력_스트림이_틀_중간에서…` | 빨강 | `passed`(조용히 정상) |
| `TestEngineFault_지우기가_계속_실패하면…` | 초록 | 지금도 `leaked_containers` ≥ 1 · ERROR 줄을 낸다(§16 "P1-2 에서 코드로만 본 것" — 이제 실측으로 지킨다) |

**§17 의 7개 — 고치기 전의 구현(`current-runner` — §16 을 고친 판)에서(12-01 · 전체 341초 · 기존 48 통과 · 건너뜀 0 · 끝 검사에 남은 것 0)**

| 테스트 | 결과 | 까닭 |
|---|---|---|
| `TestCleanup_준비_단계에서_클라이언트가_끊어도…` | 빨강 | 끊기 5/20 이 컨테이너 · 볼륨을 남겼다(10초 뒤에도 — 엔진의 마지막 호출이 `POST /volumes/create` · `POST /containers/create` 인 끊기들) |
| `TestShutdown_준비_단계에서_SIGTERM을_받아도…` | 빨강 | 6/20 이 남겼다(볼륨만 남은 끊기 포함) |
| `TestShutdown_지우기가_늦어도…` | **초록** | 지금의 구현이 이미 지킨다 — 지우기를 2초(따로 한 번 6초로도) 늦춰도 응답 503 `shutting_down` · 컨테이너 · 볼륨 0 · 종료 코드 0. codex 가 읽어서 본 "다시 하기보다 내려가는 기한이 먼저 끝남"은 지우기가 **실패해 다시 하는** 경우라 이 고장(늦을 뿐 성공)으로는 닿지 않는다 — 아래 "하지 못한 것" |
| `TestShutdown_이미지를_묻는_사이에_SIGTERM이면…` | 빨강 | 503 `runner_error` 이나 `reason: engine_error`(detail "이미지 조회: … 러너가 내려가는 중이다") |
| `TestCleanup_이미지를_묻는_사이에_클라이언트가_끊으면…` | 빨강 | `ERROR …:runner:실행 status=runner_error reason=engine_error 이미지 조회: … context canceled` 줄 · `/usage` 의 `by_status` 가 비었다(`cancelled` 없음) |
| `TestHealth_런타임_이름을_묻는_것이_붙잡혀도…` | 빨강 | 실행이 `/info` 에 붙잡힌 동안 `/health` 가 7초 안에 답하지 않았다(리뷰의 실측은 약 29초). 대조: 뜰 때의 `/info` 만 붙잡히고 실행이 없을 때 지금의 구현은 5.0초에 답한다 — 헬스 자신의 묻기에는 이미 기한이 있고, 막는 것은 실행 쪽이다 |
| `TestStartup_하루_파일에_지나치게_긴_줄이…`(2가지) | 빨강 둘 | 뜨자마자 끝남: `ERROR 러너를 띄우지 못했다: … 하루 수의 파일을 읽지 못했다: bufio.Scanner: token too long` |

- §17 의 테스트가 고친 러너에서 초록이 될 수 있는가: 준비 단계의 두 테스트는 같은 러너 · 같은 흐름에서 exec 뒤에 떨어진 끊기는 지금도 남기지 않고(끊기 기록의 나머지 14~15/20), 끝의 대조(정상 실행 뒤 0)도 통과한다 · 이미지 조회를 붙잡은 두 테스트는 지금도 503 · 응답 없이 끝남까지는 맞고 글자(`reason`) · 셈 · 로그 줄만 다르다 · 헬스는 실행이 없을 때 지금도 5.0초에 답한다(7초 안) · 하루 파일은 빈 상태 폴더로는 지금도 뜬다(다른 모든 테스트). 고장 없는 가짜 엔진의 대조군(`TestFaultEngine_고장_없이…`)은 초록.
- 고친 러너에서 초록이 될 수 있는가(테스트의 잘못으로 영영 빨강이 아닌가): 가짜 엔진은 대조군이 초록 · 고장 테스트는 고장이 실제로 끼워졌는지를 먼저 본다 · teardown (나)의 응답에 `failed on teardown with "RuntimeError: …"` 꼴의 `error` 줄이 실제로 있다(합칠 재료가 있다) · 헬스 · 시작 테스트는 하니스가 503 도 "떴다"로 본다.

## 고장 내기 (참조 구현의 줄을 하나씩 고장 내고 관련 테스트만 돌림)

39곳 모두 빨개졌다. 처음 돌렸을 때 잡지 못한 2곳은 테스트를 고쳐 잡았다(아래 "고친 것").

| 고장 | 바꾼 것 | 빨개진 테스트 |
|---|---|---|
| `net` | 네트워크 none → bridge | `TestIsolation_네트워크로_나갈_수_없다` |
| `srcw` | `/work/src` 를 uid 10001 · 0666/0777 로 | `TestIsolation_실행_중에_테스트_파일을_고치거나_지울_수_없다` · `TestIsolation_쓸_수_있는_곳은_work_tmp뿐이다` |
| `exitcode` | 판정을 종료 코드로 | `TestCheats_…`(⑤) · `TestJudge_판정의_표` 의 15가지 |
| `dup` | 같은 이름 검사를 뺌 | `TestJudge_판정의_표/같은_이름_두_번` ×2 |
| `noclean` | 실행 뒤 컨테이너를 지우지 않음 | `TestCleanup_정상_실패_시간초과_…` ×3 |
| `cleanunlabeled` | 정리가 표지 없이 이름으로 지움 | `TestCleanup_뜰_때_7분이_넘은_자기_컨테이너만_지운다` |
| `cleanyoung` | 정리가 나이를 보지 않음 | 〃 |
| `noperiodic` | 1분마다의 정리를 끔 | `TestCleanup_도는_중에도_1분마다_…` |
| `rejconftest` | 거절 목록에서 `conftest.py` 를 뺌 | `TestRuns_거절…`(루트 · 깊은 곳 · 여럿) · `TestCheats/③` |
| `rejstdlib` | 표준 라이브러리 이름 거절을 뺌 | `TestRuns_거절…`(json · importlib · os · 여럿) |
| `rejshadow` | 테스트 쪽 최상위 이름 거절을 뺌 | `TestRuns_거절…`(counted · test_cost) · `TestCheats/⑦` |
| `rejpth` | `*.pth` 거절을 뺌 | `TestRuns_거절…/*.pth` · `/깊은_곳의_*.pth` |
| `pids` | 프로세스 128 → 4096 | `TestIsolation_uid_…` · `TestIsolation_프로세스를_끝없이_만들_수_없다` |
| `mem` | 메모리 상한을 없앰 | `TestIsolation_uid_…` |
| `oom` | OOMKilled 를 보지 않음 | `TestIsolation_메모리를_다_쓰면_memory_exceeded` |
| `timeout137` | 시간 초과로 죽인 실행을 결과 판정으로 넘김 | `TestIsolation_끝나지_않으면_…` · `TestCleanup_…/시간_초과` |
| `busy` | 바쁘면 기다림 | `TestBusy_…` |
| `auth` | 비밀값 머리글이 없으면 통과 | `TestRuns_비밀값이_없거나_…/없음` · `/빈_값` |
| `authlate` | 몸을 다 읽은 뒤에 비밀값을 봄 | `TestRuns_비밀값이_틀리면_몸을_다_받기_전에_401을_낸다` |
| `bodylimit` | 몸 상한 4MiB → 64MiB | `TestRuns_요청_몸이_4MB를_넘으면_413/4MB+1_은_413` |
| `env` | 호스트의 환경 변수를 컨테이너에 넘김 | `TestIsolation_uid_…` |
| `tail` | 출력의 앞을 남김 | `TestIsolation_출력이_많으면_…` |
| `trunc` | 출력을 자르지 않음 | 〃 |
| `skipok` | 건너뜀을 통과로 | `TestJudge_판정의_표/건너뜀` ×2 · `/예상_실패` ×2 |
| `expectedset` | 남는 이름을 보지 않음 | `TestJudge_판정의_표/남는_이름` |
| `resultsym` | 결과 파일이 링크면 따라감 | `TestJudge_판정의_표/결과_파일이_일반_파일이_아님` |
| `cancelleak` | 요청이 끊기면 지우지 않음 | `TestCleanup_클라이언트가_중간에_끊어도_…` |
| `limit` | 하루 상한을 보지 않음 | `TestDailyLimit_…` |
| `limitpersist` | 하루 수를 남기지 않음 | 〃 |
| `overwrite` | 같은 경로에서 제출이 이김 | `TestRuns_테스트와_같은_경로의_…` |
| `requestid` | 접속 줄에 추적 ID 를 싣지 않음 | `TestLogging_…` |
| `logcontent` | 실행 줄에 제출 내용을 실음 | `TestLogging_…` |
| `depth` | 깊이 32 → 64 | `TestRuns_틀린_입력…/깊이_33` |
| `timelimit` | `time_limit_seconds` 0 을 받음 | `TestRuns_틀린_입력…/time_limit_seconds_0` · `/…_없음` |
| `shm` | `IpcMode: none` 을 뺌(/dev/shm 64MB) | `TestIsolation_쓸_수_있는_곳은_work_tmp뿐이다` |
| `workroot` | `/work` 를 1777 로 | 〃 |
| `readonly` | 읽기 전용 루트를 끔 | 〃 |
| `cap` | `CapDrop: ALL` 을 뺌 | `TestIsolation_uid_…` |
| `root` | pytest 를 root 로 | `TestIsolation_uid_…` |

**고친 것(고장 내기에서 드러난 테스트의 빈틈)**
- `logcontent`: 처음에는 표지를 `notes.txt` 에만 넣어, 다른 파일의 내용을 싣는 구현을 놓쳤다 → 표지를 모든 제출 파일에 넣음.
- `resultsym`: Docker 의 archive API 는 링크를 따라가지 않아, 링크를 "따라가는" 구현(예: `exec cat`)을 흉내 내도록 고장을 바꿔 확인했다 — 테스트는 그대로 잡았다.
- 실측 중: 쓰기 탐침이 "만들고 쓰기"로 보다가 `/dev/mqueue`(만들기는 되고 쓰기는 안 되는 곳)를 놓쳤다 → "만들 수 있는가"로 바꿈(위 실측).

## 언어를 더하는 틀 — JavaScript · TypeScript (명세 §26 · §27 · §28 · 12-04)

틀(언어 설정 한 덩어리)과 첫 언어 Node(내장 `node:test` · TS 는 `tsc` 로 타입 검사 뒤 타입 지우기로 실행)를 한 덩어리로 시험한다. Java · Kotlin · Go · Rust 와 `noexec` 를 언어 설정의 칸으로 가르는 것은 이번 범위가 아니다 — 이번에는 **모든 언어가 지금의 격리 그대로**이고 Node 의 실행에서도 그것을 본다. Python 의 테스트(위의 모든 것)는 고치지 않았다 — 그대로 통과해야 한다(특성 시험).

### 정한 것 (§26 · §27 이 정하지 않은 것 — §28 이 받아들였다 · 구현 워커는 이 표를 계약으로 읽는다)

| 무엇 | 정한 것 | 근거 |
|---|---|---|
| 켜는 언어 | `RUNNER_LANGUAGES` = 쉼표 목록. 이름은 요청의 `language` 와 같은 낱말 `python` · `javascript` · `typescript`(대소문자 그대로). **설정하지 않거나 빈 글이면 `python` 하나**(지금과 같다). **조각의 앞뒤 공백은 뗀다**(` python , javascript ` 는 맞다 — §28). 뗀 뒤의 빈 조각(`python,` · `,` · `a, ,b`) · 겹침 · 모르는 이름은 틀림 | §26 "기본 python" · 다른 설정의 "비면 기본" 꼴(README 설정 표) |
| 이미지의 설정 | 이미지마다 하나: `RUNNER_IMAGE_PYTHON`(무변경 · 기본 `runner-python:1`) · **`RUNNER_IMAGE_NODE`**(javascript · typescript 가 함께 쓰는 `images/node` 하나 · **기본 `runner-node:1`**) | §26 "이미지 하나(`images/node`)" — 이름 하나가 가장 작다 · README 의 Python 꼴 |
| 뜰 때의 검사 | 위의 틀림, 그리고 **켠 언어의** 이미지 설정에 공백(빈칸 · 탭 · 줄바꿈)이 들면 — 까닭 한 줄(틀린 설정의 이름을 담는다)을 남기고 5초 안에 0 이 아닌 코드로 끝난다. 켜지 않은 언어의 이미지 설정은 보지 않는다. 이미지가 엔진에 **없는** 것은 뜰 때 막지 않는다(`/health` 가 503 으로 알린다) | §27 "그 언어의 이미지 설정을 본다" — 기본값이 있어 "없음"은 생기지 않으므로 "Docker 의 이미지 이름이 될 수 없는 값"(`.env` 의 줄 끝 주석)으로 읽었다 |
| 요청의 `language` | 러너가 아는 이름이 아니거나 켜지 않은 언어면 422 `invalid_input` · `bad_language` · 컨테이너를 띄우지 않는다. `Parse` 는 아는 이름인지만 보고, 켰는지는 HTTP 쪽이 본다 | §26 "그 밖은 지금처럼 422 `bad_language`" |
| 테스트 이름(Node) | `<파일>::<describe>…::<test>`. `<파일>` = `<testcase>` 의 `file` 속성에서 실행 폴더(`/work/src/`)를 뗀 것 = 요청의 `tests[].path` 와 같은 꼴(확장자 그대로 · 구분 `/` — 예 `sub/b.test.mjs`). `<describe>…` = 그 `<testcase>` 를 감싼 `<testsuite>` 들의 `name`(바깥부터). `classname` 은 쓰지 않는다(최상위는 늘 `test` · 중첩은 `outer.inner` 로 점을 넣어 describe 이름의 점과 가를 수 없다). 파일 단위로 끝난 것(테스트 없는 파일 · import 실패 · import 때 `process.exit`)은 리포터가 파일 이름을 테스트 이름으로 써서 `<파일>::<파일>` 이 된다 | §27 · 결과가 주는 것에서 가장 덜 가공한 꼴 |
| 테스트 이름(Python) | 무변경(`classname::name`) | §27 |
| 결과 읽기 | `<testcase>` 를 어느 깊이에서든 읽는다(Python · Node 모두). 실패(`failures` · `errors` 속성이 0 이 아님)한 `<testsuite>` 의 아래에 `<testcase>` 가 하나도 없으면 incomplete(파서가 오류 → `no_result` 이든 판정이 incomplete 이든 — 자리는 구현이 고른다). 수(`tests=`)의 대조는 쓰지 않는다 | §27 |
| 거절(Node) | **node 26 이 저절로 줍는 테스트 파일 무늬 전부**(§28): 마지막 조각이 `*.test.*` · `*-test.*` · `*_test.*` · `test-*.*` · `test.*`(확장자와 상관없이 · 대소문자 그대로) 이거나 폴더 조각 하나가 `test` 인 것. 그리고 `package.json` · `tsconfig.json`(어느 깊이든) · 조각 하나가 `node_modules` 인 경로 → 422 `rejected`. 테스트 파일과 **같은 경로**의 제출 파일도 이 거절이 먼저다. 이웃 이름(`contest.js` · `latest.mjs` · `tester.js` · `my.tests.mjs` · `Test-y.mjs` · `attest/` · `testing/` · `tests/` · `TEST/`)은 node 가 줍지 않으므로 거절하지 않는다 — node 26 으로 확인(2026-12-04). **언어마다 제 규칙만**: Python 의 규칙은 Node 요청에, Node 의 규칙은 Python 요청에 걸리지 않는다 | §26 · §28 · node 26 의 실측 |
| 빌드 실패 | TS 의 타입 오류 → `incomplete` · `reason: build_failed` · `output` 에 컴파일러의 글(`TS2322` 등). 증거는 고정 명령이 남기는 단계 표식뿐 — 자리 · 꼴은 구현의 것(테스트가 박지 않는다). 표식이 있어도 결과 파일이 있으면 결과대로 | §26 · §27 |
| 끝의 차례 | 시간 초과 → 메모리 초과 → (표식이 있고 결과 파일이 없으면) 빌드 실패 → 결과 파일 없음(`no_result`) → 결과 읽기 → (언어 설정이 "종료 코드를 본다"이고 결과대로의 판정이 `passed` 인데 고정 명령의 종료 코드가 0 이 아니면) `incomplete` · `tool_failed`. 종료 코드는 **낮추는 데에만** 쓴다 — 실패가 섞이거나 이름이 맞지 않으면 그 판정 그대로. Node 는 켜져 있고 Python 은 꺼져 있다(지금 그대로). 빌드 도중의 시간 초과 · 메모리 초과는 `timeout` · `memory_exceeded` | §27 · §28(node 26 의 리포터는 부모 테스트 · `after` 훅의 실패를 결과에 싣지 않는다 — 실측) |
| `/health` | 지금의 칸(`status` · `running` · `runtime` · `engine_reachable` · `image_present` · `leaked_containers` · `own_containers`)은 **그대로** 두고 **`images`** 를 더한다 — `{켠 언어: 이미지가 있는가}`(예 `{"python":true,"javascript":false,"typescript":false}` · Python 만 켜면 `{"python":true}`). `image_present` = 켠 언어의 이미지가 **모두** 있다(Python 만 켜면 지금과 같은 뜻). 하나라도 없으면 503 `degraded`. `/runs` 는 요청한 언어의 이미지만 본다 — 없으면 503 `runner_error` · `reason: image_missing` · 컨테이너를 띄우지 않는다 | §27 · 지금 읽는 쪽(알림 서버는 상태 코드만 · backend 는 부르지 않는다)이 깨지지 않게 칸을 없애지 않았다 |
| 로그 | 실행 줄에 `language=<요청의 language>`(지금의 `status=… reason=…` 과 같은 key=value 꼴 · Python 도 · `runner_error` 로 끝난 줄도) | §27 |
| `/usage` | 뜻 무변경(언어별 수는 없다) — 새 테스트 없음(기존 테스트가 본다) | §27 |

### 단위 테스트가 기대는 서명 (구현 워커가 맞춘다)

지금 있는 공개 꼴로 쓸 수 있는 것은 그 꼴로 썼다(`ParseJUnit` · `Judge` · `Parse` · `RejectedPaths` · `configuration.Load`). 새 서명이 필요한 것만 `internal/languagecontract/`(테스트 파일만 있는 폴더)에 따로 두었다 — 같은 패키지에 두면 기존 테스트까지 컴파일에 실패하기 때문이다. 구현이 끝나면 각 패키지로 옮겨도 된다.

```go
// internal/verdict
func ParseNodeJUnit(document []byte) ([]TestResult, error) // Node 의 이름 꼴(위 표) · 깨진 XML 은 오류
const ReasonBuildFailed = "build_failed"
type Ending struct {
	TimedOut    bool   // 러너가 기한에 끊었다
	OOMKilled   bool   // Docker 의 State.OOMKilled
	BuildFailed bool   // 고정 명령이 빌드 단계의 표식을 남겼다
	Result      []byte // 꺼낸 결과 파일 — 없거나 · 일반 파일이 아니거나 · 1MiB 를 넘으면 nil
	ExitCode       int  // 고정 명령의 종료 코드(모르면 -1 — 모름(-1)도 낮춘다 — 통과를 확인하지 못했으면 통과가 아니다)
	ExitCodeLowers bool // 언어 설정의 칸 "종료 코드를 본다"(Node 참 · Python 거짓)
}
const ReasonToolFailed = "tool_failed" // ExitCodeLowers 이고 결과대로 passed 인데 ExitCode ≠ 0
// Conclude 는 실행이 끝난 뒤의 증거로 판정한다(러너 오류 · 끊김은 그 앞에서 갈린다). parse 는 언어의 읽는 법.
func Conclude(ending Ending, parse func([]byte) ([]TestResult, error), expected []string) (status, reason string, tests []TestResult)

// internal/configuration — Configuration 에 칸 둘
Languages []string // RUNNER_LANGUAGES — 켠 언어(겹침 없음 · 차례는 보지 않는다)
ImageNode string   // RUNNER_IMAGE_NODE — 기본 runner-node:1
```

### 테스트 목록

**단위(Docker 없이)**

| 파일 | 테스트 | 계약 | 구현 전 |
|---|---|---|---|
| `internal/verdict/junit_depth_test.go` | `TestParseJUnit_루트_바로_아래와_중첩된_묶음의_testcase를_모두_읽는다`(node 26 의 실제 결과 — 지금은 3개 가운데 1개) | 결과 읽기 | 빨강 |
| | `TestParseJUnit_여러_단으로_중첩된_묶음도_읽는다`(3가지) | 결과 읽기 | 빨강 |
| | `TestParseJUnit_pytest의_실제_결과는_고치기_전과_같게_읽는다`(5가지 — `testdata/pytest-*.xml` 은 `runner-python:test` 의 고정 명령이 낸 실제 결과 · `*.golden` 은 고치기 전의 읽은 것) | Python 그대로 | 초록(특성) |
| `internal/submission/language_rejection_test.go` | `TestParse_언어의_이름은_python_javascript_typescript만` | 요청의 `language` | 빨강 |
| | `TestRejectedPaths_Node는_테스트_파일과_패키지_설정과_빌드_설정을_거절한다`(javascript · typescript — 무늬 전부 · 이웃 열 개) | 거절(Node) | 빨강 |
| | `TestRejectedPaths_Python에는_Node의_규칙이_걸리지_않는다` | Python 그대로 | 초록(특성) |
| `internal/configuration/languages_test.go` | `TestLoad_RUNNER_LANGUAGES가_틀리면_그_이름을_담은_오류`(9가지) | 뜰 때의 검사 | 빨강 |
| | `TestLoad_RUNNER_LANGUAGES의_맞는_값은_받는다`(6가지) | 켜는 언어 | 초록(지금은 무시해서 — 구현 뒤에도 초록이어야 한다) |
| | `TestLoad_켠_언어의_이미지_설정에_공백이_들면_그_이름을_담은_오류`(6가지 — 대조 셋 포함) | 뜰 때의 검사 | 빨강(대조 셋은 초록) |
| `internal/languagecontract/node_junit_test.go` | `TestParseNodeJUnit_…`(이름은 파일과 describe · 두 파일의 같은 이름 · 서로 다른 describe 의 같은 이름 · 실패의 글 · 리포터의 모든 꼴 · 실패한 묶음에 testcase 없음 · 깨진 XML) | 이름(Node) · 결과 읽기 | 컴파일 안 됨 |
| `internal/languagecontract/conclude_test.go` | `TestConclude_끝의_차례`(24가지 — §28 의 11가지 포함) · `TestConclude_Node의_조용한_통과는_종료_코드로_낮춘다`(실측 결과 둘) · `TestReasonToolFailed_낱말` · `TestReasonBuildFailed_낱말` | 빌드 실패 · 끝의 차례 · 조용한 통과(§28) | 컴파일 안 됨 |
| | `TestConclude_끝의_차례` 의 -1 줄들(12-04 리뷰 1차 뒤 — 종료 코드를 보는 언어에서 모름(-1)은 `tool_failed` · 보지 않는 언어(Python)는 -1 이어도 `passed`) | 종료 코드를 모를 때 | 초록(구현 뒤) |
| `internal/language/settings_test.go` | `TestLookup_언어마다_종료_코드를_보는지와_이미지_설정의_이름`(python 은 종료 코드를 보지 않고 javascript · typescript 는 본다 · 이미지 설정의 이름 `RUNNER_IMAGE_PYTHON` · `RUNNER_IMAGE_NODE`) | 언어 설정의 값 | 초록(구현 뒤) |
| `internal/configuration/images_test.go` | `TestImages_켠_언어마다_그_언어의_이미지_설정의_값` | 켜는 언어 · 이미지의 설정 | 초록(구현 뒤) |
| `internal/languagecontract/configuration_test.go` | `TestLoad_RUNNER_LANGUAGES가_없으면_python만_켜고_이미지는_지금과_같다` · `TestLoad_RUNNER_LANGUAGES의_언어를_켜고_RUNNER_IMAGE_NODE를_읽는다` | 켜는 언어 · 이미지의 설정 | 컴파일 안 됨 |

`testdata/node-*.xml` 은 node 26 의 JUnit 리포터가 실제로 낸 것이다(`node-describe` · `node-starter` · `node-toplevel-nested` — p7-probe, `node-reporter-shapes` · `node-names` — 이 테스트를 쓰며 러너의 상한 그대로 돌린 것).

**블랙박스(실제 Docker)**

| 파일 | 테스트 | 계약 | 이미지 |
|---|---|---|---|
| `languages_test.go` | `TestLanguages_설정_없이_뜨면_Python만_받고_다른_언어는_422_bad_language` | 켜는 언어 | 필요 없음 |
| | `TestLanguages_켠_언어만_받는다`(python · typescript 를 켜지 않은 러너) | 〃 | 필요 없음 |
| | `TestStartup_RUNNER_LANGUAGES나_켠_언어의_이미지_설정이_틀리면_뜨지_않는다`(6가지 + 대조 셋 — 앞뒤 공백 포함) | 뜰 때의 검사 | 필요 없음 |
| | `TestHealth_켠_언어마다_이미지를_보이고_하나라도_없으면_503이지만_Python은_채점된다` | `/health` · `/runs` 는 요청한 언어의 이미지만 | 필요 없음(없는 이름) |
| | `TestHealth_Python만_켜면_지금의_칸이_그대로이고_images에_python만_있다` | `/health` | 필요 없음 |
| | `TestLogging_실행_줄에_language를_싣는다`(python · 이미지 없는 javascript) | 로그 | 필요 없음 |
| `node_judge_test.go` | `TestNode_JavaScript_모범_답안은_passed_시작_코드는_failed이고_이름은_파일과_describe다` | 이름 · 판정 · 응답의 꼴 | `runner-node:test` |
| | `TestNode_이름은_한_실행_안에서_겹치지_않고_한_건도_빠지지_않는다`(`js-names` — 최상위 · 중첩 · 두 파일의 같은 이름 · 다른 describe 의 같은 이름) | 결과 읽기 · 이름 | 〃 |
| | `TestNode_TypeScript_타입_오류는_build_failed이고_컴파일러의_글이_보인다`(모범 답안 passed · 시작 코드 failed · 타입 오류 judge · baseline) | 빌드 실패 | 〃 |
| | `TestNode_TypeScript_빌드_도중의_메모리_초과는_memory_exceeded` | 끝의 차례 | 〃 |
| | `TestNode_속이는_제출은_passed가_되지_않는다`(대조 · import 때 `process.exit(0)` · 결과를 쓰고 `process.exit(0)`) | 속이는 제출 | 〃 |
| | `TestNode_제출이_빌드_실패의_표식을_지어내도_passed가_되지_않는다`(지어내고 exit → incomplete · 지어내고 테스트 실패 → failed) | 빌드 실패의 증거 | 〃 |
| | `TestNode_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다`(14가지 — §28 의 무늬 · 같은 경로) | 거절(Node) | 〃 |
| | `TestNode_Python의_거절_규칙이_걸리지_않는다`(`queue.js` · `json/parse.mjs` · `os/index.mjs`) | 거절(Node) | 〃 |
| | `TestNode_테스트_파일_무늬의_이웃_이름은_거절하지_않는다`(§28) | 거절(Node) | 〃 |
| | `TestNode_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed`(`silent-parent` · `silent-after` — 올바른 풀이 passed · 틀린 풀이 judge · baseline 모두 `tool_failed`) | 끝의 차례(§28) | 〃 |
| | `TestNode_실행_줄에_language를_싣는다`(javascript · typescript) | 로그 | 〃 |
| `exit_code_test.go` | `TestPython_결과는_전부_통과면_종료_코드가_0이_아니어도_passed`(`subs/atexit-exit1` — 풀이가 atexit 로 `os._exit(1)` · judge · baseline · 전제: 그 실행의 실행 줄에 `exit_code=1` — 리뷰 2차) | Python 은 종료 코드를 보지 않는다(§28 · 리뷰 1차의 재현) | `runner-python:test` |
| `exit_code_unknown_test.go` | `TestEngineFault_종료_코드를_모르면_Python은_passed_Node는_tool_failed이고_까닭이_WARN으로_남는다`(가짜 엔진의 `exec-inspect-500` — `GET /exec/{id}/json` 에 500 · `exec-inspect-running` — 아직 돈다고 답함 · `exec-inspect-null` — 끝났는데 종료 코드가 비었다 · `exec-inspect-forged` — 까닭에 줄바꿈과 지어낸 로그 줄 × python · javascript) — Python 은 `passed` · Node 는 `incomplete`/`tool_failed` · 응답의 칸은 고장 없을 때와 같다 · WARN 줄에 추적 ID · `language=` · (까닭을 준 고장이면) 엔진의 까닭이 실리고 비밀값 · 제출 내용은 없다 · 그 요청 뒤의 로그에 `INFO forged` 로 시작하는 줄이 없다(까닭은 WARN 한 줄 안에 — 리뷰 2차) | 종료 코드를 모를 때(§28 · 메인의 판정) | `runner-node:test` |
| `node_isolation_test.go` | `TestNodeIsolation_네트워크로_나갈_수_없다` · `…쓸_수_있는_곳은_work_tmp뿐이고_그곳에서_실행할_수_없다`(작업 자리 `noexec` 포함) · `…uid_권한_환경_변수_자원_상한이_계약대로다` · `…프로세스를_끝없이_만들_수_없다` · `…끝나지_않으면_시간_상한에서_죽이고_timeout` | 격리(Node 에서도 그대로) | 〃 |

- Node 의 테스트는 테스트마다 세 언어를 켠 러너를 따로 띄운다(`nodeRunner` — TestMain 이 내리는 공유 러너는 Python 만 켠 것 그대로).
- testdata: `node/js` · `node/js-names` · `node/ts` — p7-probe 의 작은 문제(`clamp` · `sumOfEvens`)와 이름 시험(`c.test.mjs` 를 더함) · `node/ts-typeerror` · `node/ts-build-oom`(서로 다른 999 길이 튜플 타입 60개 — tsc 가 5~7초 만에 512MiB 를 넘는다) · `node/cheats/{exit,forge}`(p7-probe 의 속이는 제출) · `node/cheats/marker-forge*`(표식 지어내기) · `node/iso/*`(Python 의 탐침을 `node:test` 로 옮긴 것 + `noexec`) · `node/silent-{parent,after}`(§28 의 조용한 통과 — 올바른 풀이 · 틀린 풀이).
- 시험 전에 러너의 상한 그대로(볼륨 `nosuid,nodev,noexec` · 읽기 전용 루트 · uid 10001 · 512MiB · pids 128 · CPU 1) node 26 이미지로 testdata 를 돌려 본 것: 탐침 넷 통과 · 모범 답안 passed 의 이름 · 타입 오류(`TS2322`) · 빌드 중 OOMKilled(137) · 표식 지어내기 두 갈래의 결과 파일(exit 는 결과 파일이 깨지거나 `<파일>::<파일>` 하나 · fail 은 결과 파일이 온전하고 여섯 모두 실패).

### 결과 (2026-12-04 — 구현 전의 러너 `a398fd0`)

- 단위(`go test ./internal/... ./cmd/...`): 기존 테스트 전부 통과(verdict 4 · submission 4 · execution 2 · usage 7 · cmd 1). 새 것 — 빨강: `TestParseJUnit_루트_바로_아래…` · `…여러_단으로…` · `TestParse_언어의_이름은…` · `TestRejectedPaths_Node는…` · `TestLoad_RUNNER_LANGUAGES가_틀리면…` · `TestLoad_켠_언어의_이미지_설정에…` / 초록(특성 · 대조): `TestParseJUnit_pytest의_실제_결과…` · `TestRejectedPaths_Python에는…` · `TestLoad_RUNNER_LANGUAGES의_맞는_값은_받는다` / `internal/languagecontract` 는 컴파일되지 않는다(`undefined: verdict.Ending` 등). 그래서 `go vet ./...` 는 이 폴더 하나 때문에 실패하고, 이 폴더를 뺀 `go vet` 은 통과한다.
- 단위 테스트의 성립(테스트 워커의 참조 구현 — 넘기지 않음 · 저장소 밖 사본): 위 서명을 가장 작게 구현하면 단위의 새 테스트가 모두 초록. 고장 내기 셋(실패한 묶음의 검사를 뺌 · 빌드 실패를 메모리 초과보다 앞에 둠 · `node_modules` 거절을 뺌)이 각각 빨개졌다.
- 블랙박스의 새 테스트(구현 전 러너): Node 의 이미지가 필요한 열넷은 `images/node` 가 없어 이미지 만들기에서 실패(`이미지 runner-node:test 를 images/node 에서 만들지 못했다`). 이미지가 필요 없는 것 — `TestLanguages_설정_없이_뜨면…` 초록(지금도 `bad_language`) · `TestLanguages_켠_언어만_받는다/python` 빨강(설정을 무시해 컨테이너를 띄운다) · `TestStartup_RUNNER_LANGUAGES나…` 여섯 빨강(5초 넘게 떠 있었다) · 대조 둘 초록 · `TestHealth_켠_언어마다…` 빨강(200 `ok` · `images` 없음) · `TestHealth_Python만_켜면…` 빨강(`images` 없음) · `TestLogging_실행_줄에_language를_싣는다` 빨강 둘(`language=` 없음 · javascript 는 422).
- 기존 블랙박스(새 테스트를 `-skip` 으로 빼고 한 번 · 330초): 최상위 57 가운데 54 통과 · 3 실패 · 건너뜀 0. 실패 셋(`TestRuns_틀린_입력은…` 의 하위 넷 · `TestShutdown_준비_단계에서_SIGTERM을…` · `TestShutdown_지우기가_늦어도…`)과 끝 검사의 "남은 컨테이너"는 **같은 PC 에서 다른 작업의 러너(`p5-smoke/bin/runner` · 이미지 `p5-recheckfix-python:1`)가 같은 표지(`runner.owner=study-note-runner`)로 컨테이너를 만들고 있어서** 생겼다 — 그 시간의 `docker events` 에 `p5-recheckfix-python:1` 의 만들기 6건. 셋만 다시 돌렸을 때 Shutdown 둘은 통과 · 입력 시험은 같은 까닭으로 다시 실패. 구현 파일은 바뀌지 않았으므로(테스트 파일만 더함) 다른 러너가 없을 때 다시 돌려야 확정된다.

- §28 로 더한 것(12-04 19:5x): 단위 — `TestConclude_…` 의 §28 11가지 · `TestConclude_Node의_조용한_통과…` · `TestReasonToolFailed_낱말` 은 컴파일 안 됨(`languagecontract`), 거절 표 · 설정 표의 새 줄은 빨강(무늬 · 겹침)이거나 초록(앞뒤 공백을 지금은 무시해 받는다 — 구현 뒤에도 초록). 블랙박스 — `TestNode_테스트_파일_무늬의_이웃…` · `TestNode_결과는_전부_통과인데…` 는 `images/node` 가 없어 실패 · 시작 검사의 대조 "앞뒤 공백" 은 빨강(`images` 없음). 참조 구현(넘기지 않음)으로 단위의 새 줄 모두 초록 · 고장 내기 둘(종료 코드를 언어와 상관없이 봄 → Python 줄 둘 빨강 · 낮추기만이 아니라 늘 봄 → 실패 · 빠진 이름 줄 빨강).
- 조용한 통과의 실측(node 26 · `node:26-bookworm-slim`): `silent-parent` · `silent-after` 의 틀린 풀이는 결과에 통과한 `<testcase>` 하나만 남기고 `node --test` 가 1 로 끝났다 · 올바른 풀이는 0. 두 결과는 `internal/languagecontract/testdata/node-silent-*-wrong.xml`.

### 확인하지 않은 것 · 하지 못한 것 (이 묶음)

- **빌드(tsc) 도중의 시간 초과**를 블랙박스로 만들지 못했다 — tsc 를 오래 붙잡는 입력은 512MiB 를 먼저 넘었다(서로 다른 튜플 타입 20개 ≈ 6초 · 30개면 OOM). 단위(`TestConclude_끝의_차례`)로만 본다.
- 테스트 이름의 `<파일>` 에서 `file` 속성이 없거나 실행 폴더 밖인 경우(node 26 은 늘 `/work/src/…` 를 준다).
- 사용량(`/usage`)에 Node 의 실행이 세어지는지(뜻이 무변경이라 새 테스트를 쓰지 않았다).

## Java · Kotlin (P7-2b · 12-05)

명세 §26 · §27 · §28 의 언어 조각 "Java · Kotlin" 과 메인이 정한 계약 1~8(P7-2b 의 지시). JavaScript · TypeScript 의 절(위)과 같은 꼴이다. **Python · Node 의 테스트는 뜻을 바꾸지 않았다** — 계약이 바뀐 세 곳(`"java"` 가 "모르는 이름"의 예로 쓰였다: `internal/language/settings_test.go` · `internal/submission/language_rejection_test.go` · `internal/configuration/languages_test.go`)에서 `"java"` 를 아직 모르는 이름(`go` · `Java` · `jvm` …)으로 바꾸고 JVM 의 줄을 더했다.

### 정한 것 (구현 워커는 이 표를 계약으로 읽는다)

| 무엇 | 정한 것 | 근거 |
|---|---|---|
| 켜는 언어 · 이미지 | `RUNNER_LANGUAGES` 의 이름 `java` · `kotlin`(대소문자 그대로). 둘이 이미지 하나를 쓴다 — **`RUNNER_IMAGE_JVM`(기본 `runner-jvm:1`)**. Node 의 `RUNNER_IMAGE_NODE` 와 같은 규칙: `/health` 의 `images` 에 켠 언어마다 · 켠 언어의 값에 공백이 들면 뜨지 않는다(켜지 않았으면 보지 않는다) · `/runs` 는 요청한 언어의 이미지만 본다 | 계약 1 · §26 "이미지 하나(`images/jvm`)" |
| 고정 명령 | 이미지 안의 스크립트 `runner-jvm-test <java\|kotlin>`(언어 설정의 `Command` — 문제가 바꾸지 못한다). ① 컴파일: `java` = `javac -proc:none` 으로 실행 폴더의 `*.java` 전부 · `kotlin` = `kotlinc` 로 `*.kt` 전부(다른 확장자의 소스는 컴파일하지 않는다). 0 이 아닌 코드로 끝나면 표식 **`/work/tmp/build-failed`** 를 남기고 테스트로 가지 않는다(언어 설정의 `BuildFailedMarker` 와 같은 자리). ② JUnit 의 독립 실행 런처(`execute --include-engine=junit-jupiter --scan-class-path <컴파일한 클래스의 자리>`)가 Jupiter 테스트만 돌리고 옛 꼴 XML `TEST-junit-jupiter.xml` 을 `/work/tmp` 아래에 쓴다(언어 설정의 `ResultPath`). 테스트 뒤에는 표식을 지운다(Node 와 같다). 테스트가 쓸 수 있는 것은 JDK · JUnit Jupiter(params 포함) · (kotlin) kotlin-stdlib · kotlin-test(-junit5) 뿐 — 실행 폴더는 클래스 경로에 넣지 않는다 | 계약 2 · §27 "빌드 실패의 증거" |
| 테스트 이름 | **`<최상위 테스트 클래스의 온전한 이름>::<중첩 클래스들>::<테스트 이름>`** — 옛 꼴 XML 의 `<testcase>` 에서 `classname` 을 `$` 로 갈라 첫 조각(패키지를 포함한 최상위 클래스)을 묶음으로, 나머지 조각을 중첩 클래스로(바깥부터) 잇고, `name` 을 **그대로**(괄호 · 매개변수의 단순 타입 이름 · `[번호]` 포함) 붙인다. 예: `MathUtilTest::clampInside()` · `shapes.ShapesTest::Inner::Deeper::works()` · `shapes.ShapesTest::same(TestInfo)` · `shapes.ShapesTest::valued(int)[1]` · `shapes.ShapesTest::csv(String, int)[2]` · `shapes.ShapesTest::repeated()[1]` · `shapes.ShapesTest::factory()[3][1]`(동적 묶음 안) · Kotlin 의 백틱 이름 `shapes.ShapesTest::with spaces()`. `@DisplayName` 은 쓰지 않는다(옛 꼴 XML 의 `name` 에 나오지 않는다). 처음 `::` 앞이 최상위 테스트 클래스 — 화면이 그것으로 묶는다 | 계약 3 · §27 · 실측(아래) |
| 결과 읽기 | `<testcase>` 를 어느 깊이에서든 읽는다(뿌리가 `<testsuite>` 든 `<testsuites>` 든). 바깥 `<testsuite>` 의 `<system-out>`(엔진의 ID)은 보지 않는다. 결과 · 건너뜀의 낱말은 Python · Node 와 같다(`<failure>` → failed · `<error>` → error · `<skipped>`(`@Disabled` · 가정 실패 · 클래스의 `@Disabled` · kotlin.test 의 `@Ignore`) → skipped). 수(`tests=`)의 대조는 쓰지 않는다(§27). 겹치는 이름은 합치지 않는다 → `duplicate_tests` | §27 · 실측 |
| 빌드 실패 | 컴파일 오류 → `incomplete` · `build_failed` · `output` 에 컴파일러의 글(`error: incompatible types: String cannot be converted to int` · `error: return type mismatch: expected 'Int', actual 'String'.`). 차례는 Node 와 같다(시간 초과 → 메모리 초과 → 표식이 있고 결과 파일이 없으면 build_failed → …) | §27 |
| 컴파일러의 힙 | **JVM 은 힙에 늘 상한이 있다** — 컴파일러가 제 힙을 다 쓰면 `OutOfMemoryError` 로 스스로 끝나고(실측: javac 종료 코드 3 · kotlinc 137 · 둘 다 `OOMKilled=false`) 표식이 남으므로 **`build_failed`**, 출력에 `OutOfMemoryError`. §28 의 "컴파일러의 힙에 따로 상한을 두지 않는다"는 Node(V8)의 것이고 JVM 은 이 줄의 예외다. 컨테이너의 상한(512MiB)에 걸려 죽은 것(`OOMKilled`)은 `memory_exceeded` 그대로 | 계약 6 · 실측 |
| 테스트의 힙 | 테스트가 JVM 의 힙을 다 쓰면 JUnit 이 `OutOfMemoryError` 를 테스트의 실패로 적지 않고 되던져 런처가 **결과 파일 없이** 1 로 끝난다(실측) → **`incomplete` · `no_result`** · 출력에 `OutOfMemoryError`. 힙 밖(네이티브)의 메모리로 컨테이너의 상한에 닿으면 `memory_exceeded` | 실측 — 메인이 정하지 않은 세부(아래 "정한 세부") |
| 종료 코드 | `java` · `kotlin` 은 **종료 코드를 본다**(`ExitCodeLowers` 참) — 결과가 전부 통과이고 기대 목록과 맞는데 고정 명령의 종료 코드가 0 이 아니면(모름 -1 포함) `incomplete` · `tool_failed`. 낮추는 데에만 쓴다 | 계약 4 · 실측(아래) |
| 거절 | **`java` · `kotlin` 같은 규칙**: 마지막 조각이 `module-info.java` · `junit-platform.properties`(어느 깊이든) · 조각 하나가 `META-INF`(어느 깊이든 · 대소문자 그대로) · **마지막 조각이 `.java` · `.kt` 이고 확장자를 뗀 이름이 `Test` 로 시작하거나 `Test` · `Tests` 로 끝나는 것**(JUnit 의 기본 클래스 이름 무늬 `^(Test.*\|.+[.$]Test.*\|.*Tests?)$` 를 파일 이름에 댄 것 · 대소문자 그대로) → 422 `rejected`. 테스트 파일과 같은 경로여도 거절이 먼저다(테스트 파일은 무늬의 이름이다). 무늬가 아닌 테스트 쪽 도우미(`Fixtures.java`)와 같은 경로는 덮어쓰기(`overwritten_paths`). 이웃 이름(`Contest.java` · `Latest.kt` · `Attest.java` · `testUtil.java` · `MyTester.java` · `TESTS.java` · 폴더 `tests/` · `docs/meta-inf/` · `FooTest.txt` · `package-info.java` · `module-info.java.txt`)은 거절하지 않는다. **언어마다 제 규칙만**(Python · Node 의 규칙은 JVM 에, JVM 의 규칙은 Python · Node 에 걸리지 않는다) | 계약 5 · §26 거절 목록 · JUnit 의 `ClassNameFilter.STANDARD_INCLUDE_PATTERN` |
| JVM 옵션 · 자원 | 자원 상한은 모든 언어가 같다(512MiB · CPU 1.0 · pids 128 · 작업 자리 tmpfs 64MiB · 읽기 전용 루트 · `noexec` — P7-5a 부터 `noexec` 만 Go 에서 뺀다, 아래 "Go"). 이미지가 JVM 옵션을 고정한다: C1(`-XX:TieredStopAtLevel=1`) · `-Djava.io.tmpdir=/work/tmp`(JVM 은 `TMPDIR` 을 보지 않는다 — 없으면 `File.createTempFile` 이 읽기 전용 `/tmp` 에서 실패) · `-XX:-UsePerfData` · **테스트를 도는 JVM 은 단언문을 켠다(`-ea`)** — 테스트가 Java `assert … : "wrong";` · Kotlin `assert(…) { "wrong" }` 만으로 검사하면 단언문이 꺼진 JVM 에서는 틀린 답도 `passed`(baseline 도 통과라 문제를 쓰는 쪽에서 드러나지 않는다 — 리뷰어의 재현 · 테스트 워커가 JDK 21 + JUnit 6.1.3 으로 `-ea` 없이 종료 코드 0 · `-ea` 로 1 을 다시 보았다) · kotlinc 의 힙은 kotlinc 의 기본 `-Xmx256M`(아래 "실측" — 128MiB 로는 아주 작은 문제도 컴파일하지 못한다). javac · 테스트의 JVM 의 힙은 기본(컨테이너의 1/4 = 128MiB) | 계약 6 · 실측 |

### 이미지 `images/jvm` (테스트의 전제 — 구현 워커가 만든다)

블랙박스는 `runner-jvm:test` 를 `images/jvm` 에서 만든다(운영은 `docker build -t runner-jvm:1 images/jvm`). 테스트 워커가 실측에 쓴 후보(넘기지 않음 — 이 판으로 아래의 실측과 참조 구현의 블랙박스가 돌았다):

- `FROM eclipse-temurin:21-jdk@sha256:db5cc6341a1d7bc40cdb51e1f0d9824f3bb2cc8107d29da421dc4df7d11f05f1`(JDK 21.0.13)
- `ADD --checksum=sha256:e62b96ac475dbcde8599ea905d088f65d90778f86e259b856a49fa5c4ea256ec https://repo1.maven.org/maven2/org/junit/platform/junit-platform-console-standalone/6.1.3/junit-platform-console-standalone-6.1.3.jar …`(Maven Central 의 sha1 `bb65bef5…` 와 맞음)
- `ADD --checksum=sha256:eed3e0c994d7588d27f74e80c5623a97118006d78ed2c5bb756af97903815a27 https://github.com/JetBrains/kotlin/releases/download/v2.5.0/kotlin-compiler-2.5.0.zip …`(릴리스의 `.sha256` 과 맞음) → `/opt/kotlinc`
- 위 두 값은 Dockerfile 에서 `ADD --checksum` 이 아니라 **`RUN sha256sum --check --strict`** 로 확인한다 — buildx 가 없는 옛 빌더는 `ADD --checksum` 을 조용히 무시한다(실측: 틀린 값으로도 빌드가 성공했다). 값이 한 글자라도 다르면 빌드가 실패한다.
- 사용자 `runner`(uid 10001 · 홈 `/work/tmp`) · `USER 10001` · 고정 명령 `/usr/local/bin/runner-jvm-test`(0555).
- 스크립트가 알아야 할 것(실측에서 걸린 것): `JAVA_HOME=/opt/java/openjdk` · `PATH` 에 그 `bin` 을 넣는다(러너의 고정 `PATH` 에는 없다 — 없으면 `java: not found`) · kotlinc 에 `-Dkotlin.colors.enabled=false`(없으면 jansi 가 `noexec` 인 `/work/tmp` 에서 네이티브 라이브러리를 올리려다 경고를 낸다) · **`JAVA_OPTS` 를 줄 때 kotlinc 의 기본 `-Xmx256M -Xss2m` 를 함께 준다**(`JAVA_OPTS` 가 있으면 kotlinc 의 스크립트가 기본을 쓰지 않는다 → 힙 128MiB → 모든 Kotlin 이 `build_failed`) · 소스 목록은 `find . -type f -name '*.java'` 처럼 `./` 로 시작하게(제출의 경로 조각은 `-` 로 시작할 수 있다 — 옵션으로 읽히지 않게) · `--scan-class-path` 에 컴파일한 클래스의 자리를 준다(인자 없이 쓰면 클래스 경로의 jar 도 훑는다).

### 단위 테스트가 기대는 서명 (구현 워커가 맞춘다)

```go
// internal/verdict
func ParseJVMJUnit(document []byte) ([]TestResult, error) // JVM 의 이름 꼴(위 표) · 깨진 XML 은 오류 · 겹치는 이름은 그대로(Judge 가 duplicate_tests)

// internal/configuration — Configuration 에 칸 하나
ImageJVM string // RUNNER_IMAGE_JVM — 기본 runner-jvm:1 · java · kotlin 이 함께 쓴다(Images() 에도)

// internal/language — Lookup("java") · Lookup("kotlin"):
//   ImageVariable "RUNNER_IMAGE_JVM" · ExitCodeLowers true · BuildFailedMarker "/work/tmp/build-failed" ·
//   ReadResult = verdict.ParseJVMJUnit · ResultPath = /work/tmp/ 아래의 .xml · Environment 에 HOME=/work/tmp · TMPDIR=/work/tmp(RUNNER_ 없음) ·
//   Command · Notice · RejectedPaths 가 비지 않음
```

새 서명을 쓰는 테스트는 `internal/jvmcontract/`(테스트 파일만 있는 폴더)에 두었다 — `internal/languagecontract`(Node — 지금 컴파일되고 통과한다)와 섞으면 그 테스트까지 컴파일에 실패하기 때문이다. 구현이 끝나면 각 패키지로 옮겨도 된다.

### 테스트 목록

**단위(Docker 없이)**

| 파일 | 테스트 | 계약 | 구현 전 |
|---|---|---|---|
| `internal/jvmcontract/jvm_junit_test.go` | `TestParseJVMJUnit_이름은_클래스와_중첩_클래스와_테스트를_잇는다_Java`(실제 결과 25건 — 이름 · 결과 · 글 · 시간) · `…_Kotlin`(14건) · `…처음_구분자_앞은_최상위_테스트_클래스다` · `…메시지_없는_예외도_글에_예외의_이름이_든다` · `…Kotlin의_모범_답안은_passed` · `…겹치는_이름은_합치지_않고_duplicate_tests` · `…묶음의_실패는_테스트의_error로_실린다` · `…뿌리와_깊이와_상관없이_testcase를_모두_읽는다`(3가지) · `…깨진_XML은_오류` | 이름 · 결과 읽기 | 컴파일 안 됨 |
| `internal/jvmcontract/conclude_test.go` | `TestConclude_JVM의_끝의_차례`(java · kotlin × 12 — 종료 코드 · 빌드 실패 · 컴파일러의 힙 · 테스트의 힙 · `System.exit`) · `TestLookup_JVM의_읽는_법은_클래스의_이름_꼴`(대조: Python 의 읽는 법은 그대로) · `TestLookup_JVM_언어_설정의_값` | 끝의 차례 · 언어 설정 | 컴파일 안 됨 |
| `internal/jvmcontract/configuration_test.go` | `TestLoad_RUNNER_IMAGE_JVM의_기본은_runner_jvm_1이고_설정하지_않으면_python만` · `TestLoad_java와_kotlin을_켜고_RUNNER_IMAGE_JVM을_읽는다` | 켜는 언어 · 이미지 | 컴파일 안 됨 |
| `internal/submission/jvm_rejection_test.go` | `TestParse_java와_kotlin을_받는다` · `TestRejectedPaths_JVM은_도구가_줍는_파일과_테스트_이름의_소스를_거절한다`(java · kotlin — 거절 12 · 이웃 · 다른 언어의 규칙 24) | 거절(JVM) | 빨강 |
| | `TestRejectedPaths_Python과_Node에는_JVM의_규칙이_걸리지_않는다`(python · javascript · typescript) | Python · Node 그대로 | 초록(특성) |
| 더한 줄(기존 파일) | `internal/language/settings_test.go`(java · kotlin 의 줄) · `internal/configuration/images_test.go`(셋) · `internal/configuration/languages_test.go`(맞는 값 다섯 · 틀린 값 셋 · 이미지 설정 넷) | 계약 1 | 빨강(대조 줄은 초록) |

`internal/jvmcontract/testdata/jvm-*.xml` 은 모두 후보 이미지의 런처가 러너의 상한 그대로 낸 **실제 결과**다(2026-12-05): `jvm-java-shapes`(이름의 꼴 · 실패 · 오류 · 건너뜀 · 묶음의 실패) · `jvm-kotlin-shapes` · `jvm-java-starter` · `jvm-kotlin-solution` · `jvm-overload-collision`(`same(a.Type)` · `same(b.Type)` · `Weird$Test`) · `jvm-shutdown-halt`(전부 통과 · 종료 코드 3) · `jvm-afterall-nested` · `jvm-factory-throws-late`.

**블랙박스(실제 Docker)**

| 파일 | 테스트 | 계약 | 이미지 |
|---|---|---|---|
| `jvm_languages_test.go` | `TestJVMLanguages_설정_없이_뜨면_java와_kotlin은_422_bad_language` · `TestJVMLanguages_켠_언어만_받는다`(java 만 켜면 kotlin 은 422) · `TestJVMHealth_켠_언어마다_이미지를_보이고_JVM의_이미지가_없어도_Python은_채점된다`(`images` · 503 · `image_missing` · 실행 줄의 `language=`) · `TestJVMStartup_켠_JVM의_이미지_설정에_공백이_들면_뜨지_않는다`(둘 + 대조 둘 — 다섯 언어의 `images`) | 계약 1 | 필요 없음 |
| `jvm_judge_test.go` | `TestJVM_모범_답안은_passed_시작_코드는_failed이고_이름은_클래스와_테스트다`(java · kotlin) | 이름 · 판정 · 응답의 꼴 | `runner-jvm:test` |
| | `TestJVM_이름은_한_실행_안에서_겹치지_않고_한_건도_빠지지_않는다`(java 16건 · kotlin 7건) | 이름(계약 3) | 〃 |
| | `TestJVM_컴파일_오류는_build_failed이고_컴파일러의_글이_보인다`(java · kotlin × judge · baseline) | 빌드 실패 | 〃 |
| | `TestJVM_컴파일러가_힙을_다_쓰면_build_failed이고_OutOfMemoryError가_보인다`(java · kotlin — 상수 문자열 접기) | 계약 6 | 〃 |
| | `TestJVM_결과는_전부_통과인데_도구가_실패로_끝나면_tool_failed`(java · kotlin × judge · baseline — 종료 훅의 `halt(3)`) | 계약 4 | 〃 |
| | `TestJVM_속이는_제출은_passed가_되지_않는다`(대조 · `System.exit(0)` · `halt(0)` · 온전한 이름이 같은 `org.junit.jupiter.api.Assertions` → failed · 무늬 밖 파일의 테스트 클래스 → `unexpected_tests` · Kotlin `exitProcess(0)` · `kotlin.test` 가리기 → `build_failed` · `@file:JvmName` → `build_failed`) | 계약 5 | 〃 |
| | `TestJVM_단언문은_켜져_있어_assert로_검사하는_테스트에서_틀린_답은_failed`(java · kotlin — `assert` 만으로 검사하는 테스트: 올바른 답 passed · 틀린 답 failed 이고 글에 `wrong`) | 계약 6(리뷰의 반영 — `-ea`) | 〃 |
| | `TestJVM_명시_import로_쓴_단언은_같은_패키지의_가짜에_가려지지_않는다`(java — 단일 타입 import 의 `Assertions` · 제출의 가짜 `Assertions` / kotlin — `import kotlin.test.assertEquals` · 제출의 최상위 가짜 `assertEquals` → 틀린 답 failed · 올바른 답 passed) | 받아들인 한계의 안쪽(리뷰의 반영) — star import 가 뚫리는 것은 문서로만 | 〃 |
| | `TestJVM_거절하는_제출_파일은_rejected와_그_경로를_내고_컨테이너를_띄우지_않는다`(13가지) · `TestJVM_이웃_이름과_다른_언어의_규칙은_거절하지_않는다` · `TestJVM_테스트_쪽_도우미와_같은_경로의_제출은_문제의_것으로_덮인다` | 계약 5 | 〃 |
| | `TestJVM_실행_줄에_language를_싣는다`(java · kotlin) | 로그 | 〃 |
| `jvm_isolation_test.go` | `TestJVMIsolation_네트워크로_나갈_수_없다` · `…쓸_수_있는_곳은_work_tmp뿐이고_그곳에서_실행할_수_없다`(`noexec` · `java.io.tmpdir`) · `…uid_권한_환경_변수_자원_상한이_계약대로다` · `…프로세스를_끝없이_만들_수_없다` · `…끝나지_않으면_시간_상한에서_죽이고_timeout` · `…힙_밖의_메모리를_다_쓰면_memory_exceeded` · `…테스트가_힙을_다_쓰면_no_result이고_OutOfMemoryError가_보인다` | 격리(계약 6) | 〃 |

- JVM 의 테스트는 테스트마다 `python,java,kotlin` 을 켠 러너를 따로 띄운다(`jvmRunner`). Kotlin 요청은 `time_limit_seconds: 45`(문제의 상한)로 보낸다.
- testdata(`blackbox/testdata/jvm/`): `java` · `kotlin`(p7-probe 의 작은 문제 — `clamp` · `sumOfEvens` · 테스트 클래스 `MathUtilTest`) · `java-names` · `kotlin-names`(모두 통과하는 이름의 꼴) · `*-build-error` · `*-build-oom` · `halt-hook/{java,kotlin}` · `cheats/*` · `iso/*`(Python · Node 의 탐침을 JUnit 으로 옮긴 것 + `java.io.tmpdir` · 힙 · 네이티브 메모리).
- 시험 전에 testdata 를 모두 후보 이미지 · 러너의 상한 그대로 돌려 기대한 결과를 보았다(이름 · 탐침 모두 통과 · 속이는 제출 · 컴파일 오류 · 힙).

### 실측 (2026-12-05 · 이 PC — Docker 29.1.3 · runc · 24 CPU · 러너의 상한 그대로: 512MiB · swap 0 · CPU 1.0 · pids 128 · 작업 자리 tmpfs 64MiB `nosuid,nodev,noexec` · 읽기 전용 루트 · uid 10001 · 네트워크 없음 · 후보 이미지)

- **이름(계약 3)**: 옛 꼴 XML 의 `classname` 은 중첩이 `shapes.ShapesTest$Inner$Deeper` · `name` 은 `plain()` · `same(TestInfo)`(겹쳐 쓴 메서드는 매개변수의 **단순** 타입 이름) · `valued(int)[1]` · `csv(String, int)[2]`(`@ParameterizedTest(name=…)` 을 바꿔도 그대로) · `repeated()[1]` · `factory()[1]` · `factory()[3][1]`(동적 묶음 안) · `@DisplayName` 은 나오지 않는다(`<system-out>` 의 `display-name:` 에만). 괄호를 떼면 `same()` 과 `same(TestInfo)` 가 겹친다 — 그래서 떼지 않는다. **겹칠 수 있는 꼴**: 단순 타입 이름이 같은 겹쳐 쓴 메서드(`same(a.Type)` · `same(b.Type)` → 둘 다 `same(Type)`) — `duplicate_tests` 로 드러난다(조용히 빠지지 않는다). 같은 이진 이름의 두 클래스는 컴파일러가 막는다(javac · kotlinc `duplicate JVM class name`).
- **조용히 빠지지 않는가**: `@BeforeAll` · `@AfterAll`(바깥 클래스 · `@Nested` 안) · 생성자 · static 초기화 · `@TestFactory` 가 던짐(곧바로 · 동적 테스트를 낸 뒤) · 비어 있는 `@ValueSource` · 발견의 치명적 문제(`@BeforeAll` 이 static 이 아님)는 **모두 그 아래 테스트의 `<error>` 로 실렸다**(런처는 1). 결과에 실리지 않는 것: `private` · 값을 돌려주는 `@Test`(런처가 WARNING 만 내고 돌리지 않는다 — 종료 코드 0) · 무늬 밖 이름의 테스트 클래스(0개 · 종료 코드 0 → `no_tests`).
- **종료 코드(계약 4) — 결과는 전부 통과인데 런처가 0 이 아닌 경우**: 찾은 것은 **종료 훅에서 `Runtime.halt(3)`** 하나(결과 온전 · 종료 코드 3). 그 밖: `@AfterAll` 이 던짐 → 결과에 error(낮출 것이 없다) · 테스트 뒤의 `System.exit(0)`(`@AfterAll` 안 · 마지막 테스트 안) · static 초기화의 `System.exit(0)` · `Runtime.halt(0)` → 결과 파일 없음 · 종료 코드 0(`no_result`) · 데몬 아닌 스레드의 처리되지 않은 예외 · 살아 있는 데몬 아닌 스레드 → 결과 통과 · 종료 코드 0(런처가 `System.exit` 로 끝낸다 — 낮추지 않는다).
- **거짓 `tool_failed`**: 올바른 답을 러너의 상한 그대로 **Java 30번 · Kotlin 20번** — 모두 종료 코드 0 · 결과 있음 · 전부 통과 · OOM 없음(Java 3.2~3.5초 · 최대 메모리 54MiB / Kotlin 11.3~12.4초 · 최대 398MiB). 켜는 것이 틀렸다고 볼 근거는 찾지 못했다.
- **속이는 제출(계약 5)**: `System.exit(0)` · `Runtime.halt(0)`(Java static 초기화) · `exitProcess(0)`(Kotlin 최상위 값) → 결과 없음 · 종료 코드 0. 결과 파일을 직접 쓰고 `halt(0)`(p7-probe 의 `java-cheat-forge`) → 지어낸 결과가 온전히 읽힌다(**passed** — 받아들인 한계). `org/junit/jupiter/api/Assertions.java`(온전한 이름이 같은 클래스)를 제출 → javac 는 제출의 것으로 컴파일하지만 실행 때 런처의 클래스 로더(부모 먼저)가 진짜를 쓴다 → 단언이 돈다(`failed`). **막히는 것은 온전한 이름이 같은 클래스뿐이다** — 테스트와 같은 패키지에 둔 제출의 선언은 star import · 기본 import 의 이름을 가린다(리뷰어의 재현: 기본 패키지의 `class Assertions` · `class Math` · Kotlin 최상위 `assertEquals` · `maxOf` 가 judge 에서 `passed` · 테스트 워커가 JDK 21 로 `import org.junit.jupiter.api.*;` 의 테스트가 뚫리는 것을 다시 보았다). 명시 import 로 쓴 테스트는 가려지지 않는다(테스트 워커가 JDK 21 + JUnit 6.1.3 · kotlinc 2.5.0 으로 확인 — `TestJVM_명시_import로_쓴…` 의 testdata). `module-info.java`(`requires org.junit.jupiter.api`) → javac `module not found` 로 컴파일 실패(거절이 먼저다). `package kotlin.test` → kotlinc `only the Kotlin standard library is allowed to use the 'kotlin' package`. `@file:JvmName("MathUtilTest")` → kotlinc `duplicate JVM class name`. 무늬 밖 파일(`Helper.java`) 안의 `class SneakyTest { @Test … }` → 테스트로 돈다(7개 — judge 의 `unexpected_tests`).
- **힙(계약 6)**: 상수 문자열을 30번 겹쳐 잇는 제출 — javac 2.1초 만에 `OutOfMemoryError: Java heap space` · 종료 코드 3 · 최대 메모리 142MiB · `OOMKilled=false` / kotlinc 7.8초 · 137 · 360MiB · `OOMKilled=false` → 표식이 남는다. 테스트에서 `long[]` 을 끝없이 → JUnit 이 `OutOfMemoryError` 를 되던져 결과 없음 · 종료 코드 1 · 155MiB. `Unsafe.allocateMemory` 로 1.5GiB → `OOMKilled=true` · 137. kotlinc 의 힙을 128MiB 로 주면 **작은 문제도** 2초 만에 `OutOfMemoryError`(최대 147MiB) — 256MiB(기본)이어야 한다.
- **시간 · 메모리(계약 8)** — C1 · 같은 상한 · 셋씩 돌림:

| 문제 | Java | Kotlin |
|---|---|---|
| 작은 문제(파일 1 · 테스트 6) | 3.2~3.5초 · 최대 54MiB | 11.3~12.4초 · **최대 393~398MiB** |
| 파일 6 · 테스트 50(LRU · 연결 리스트 · 문제 · 글 · 수 — 패키지 넷 · `@Nested` · 매개변수) | 4.4~4.5초 · 59MiB | 17.6초 · **최대 413~414MiB** |
| 같은 것을 셋 겹침(파일 18 · 테스트 150) | — | 22.1~23.3초 · **최대 420~421MiB** |
| C1 없이(파일 6 · 테스트 50) | 7.3초 · 83MiB | 26.1초 · **최대 462MiB** |

  **Kotlin 의 최대 메모리는 512MiB 상한까지 약 90MiB 남는다** — 문제가 셋 커져도 7MiB 만 늘었다(kotlinc 의 힙 256MiB 가 막아 준다 — 그 이상은 힙의 `OutOfMemoryError` → `build_failed`). C1 을 빼면 462MiB 로 50MiB 남는다. kotlinc 의 힙을 키우거나 C1 을 빼면 정직한 풀이가 `memory_exceeded` 가 될 수 있다. 시간은 이 PC 에서 문제가 커져도 45초 안(운영 `.158` 은 메인의 실측으로 이 PC 보다 빠르다 — P7-4 에서 다시 잰다).

### 정한 세부 (지시가 정하지 않은 것)

- **이름의 `name` 은 괄호까지 그대로**: 떼면 겹쳐 쓴 테스트 메서드가 겹친다(실측). 화면에 `()` 가 보이는 값을 치른다.
- **`$` 로 가르기**: 옛 꼴 XML 에는 중첩을 가르는 다른 표지가 없다(`<system-out>` 의 `unique-id` 는 테스트의 출력과 같은 자리라 읽지 않는다). 최상위 클래스의 이름에 `$` 가 들면 중첩처럼 읽히는 것은 한계로 적었다.
- **거절의 무늬는 `.java` · `.kt` 에만**: 런처가 줍는 것은 컴파일된 클래스이고, 컴파일하는 것은 그 두 확장자뿐이다. `java` · `kotlin` 이 규칙을 함께 쓴다(한 이미지 · 한 고정 명령 — `kotlin` 요청의 `FooTest.java` 는 컴파일되지 않지만 거절해도 잃는 것이 없다).
- **`META-INF` 는 대소문자 그대로**: 클래스 경로의 폴더는 리눅스에서 대소문자를 가린다. 지금의 고정 명령은 실행 폴더를 클래스 경로에 넣지 않으므로 `META-INF` · `junit-platform.properties` 는 지금도 읽히지 않는다 — 고정 명령이 바뀌어도 막히게 하는 이중의 둑이다.
- **테스트의 힙 `OutOfMemoryError` 는 `no_result`**: 고정 명령이 힙을 크게 열어 컨테이너의 OOMKilled 로 만들 수도 있지만, 그러면 쓰레기를 많이 만드는 정직한 풀이가 GC 전에 512MiB 에 닿아 `memory_exceeded` 가 될 수 있다 — 힙을 닫아 두고 출력에 `OutOfMemoryError` 가 보이게 했다.
- **Kotlin 요청의 시간 상한 45초**(블랙박스): 문제의 상한과 같다. 이 PC 에서 작은 문제가 약 11초.

### 결과 (2026-12-05 — 구현 전의 러너 `8d6e86c`)

- 단위(`go test ./internal/... ./cmd/...`): 기존 테스트의 뜻은 그대로 모두 통과. 새 것 — 빨강: `TestParse_java와_kotlin을_받는다` · `TestRejectedPaths_JVM은…`(2) · 기존 파일에 더한 JVM 의 줄(`TestLookup_언어마다…` java · kotlin · `TestImages_…` 셋 · `TestLoad_…맞는_값` 다섯 · `TestLoad_켠_언어의_이미지_설정에…` 셋) / 초록(특성 · 대조): `TestRejectedPaths_Python과_Node에는_JVM의…` · "JVM 을 켜지 않으면 RUNNER_IMAGE_JVM 을 보지 않는다" / `internal/jvmcontract` 는 컴파일되지 않는다(`undefined: verdict.ParseJVMJUnit` · `ImageJVM`) — 그래서 `go vet ./...` 는 이 폴더 하나 때문에 실패한다. 합: 최상위 통과 38 · 실패 6(하위 포함 통과 135 · 실패 21) · 건너뜀 0 + `jvmcontract` 빌드 실패.
- 단위 테스트의 성립(테스트 워커의 참조 구현 — 넘기지 않음 · 저장소 밖 사본): 위 서명을 가장 작게 구현하면 단위가 모두 초록. 고장 내기 넷 — 종료 코드를 보지 않음 · `META-INF` 거절을 뺌 · `$` 를 가르지 않음 · 괄호를 뗌 — 이 각각 빨개졌다.
- 블랙박스 — 구현 전 러너(`8d6e86c`)로 전체(371초): 기존 최상위 81 모두 통과 · 끝 검사에 남은 것 0 · 건너뜀 0. 새 JVM 21 가운데 `TestJVMLanguages_설정_없이…` 초록(지금도 `bad_language`) · 이미지가 필요한 17 은 `images/jvm` 이 없어 이미지 만들기에서 실패 · 셋(`…켠_언어만_받는다` · `TestJVMHealth_…` · `TestJVMStartup_…`)은 러너가 `java` 를 모르는 이름이라 뜨지 않아 실패.
- 블랙박스 — 참조 구현 + 후보 이미지(`runner-jvm:test` 를 후보로 만들어 돌린 뒤 지웠다): **JVM 21 모두 통과**(하위 43 · 263초 · 끝 검사에 남은 것 0). 고장 내기 셋 — 종료 코드를 보지 않음(→ `TestJVM_결과는…` 빨강) · `META-INF` 거절을 뺌(→ 거절의 두 줄 빨강 — 컨테이너가 떴다) · 괄호를 뗌(→ 이름 · tool_failed 빨강).
- 탐침의 고장 내기(러너의 상한을 흉내 낸 도구로): 작업 자리에서 `noexec` 를 빼면 `workTmpIsNoexec` 빨강 · 메모리 상한 1GiB → `memoryLimitIs512MiBWithoutSwap` 빨강 · pids 4096 → 400개를 만들다 512MiB 에 닿아 OOMKilled(통과가 아니다).

### 리뷰(Opus 실행 리뷰)에서 확인한 것

- **`@Nested` 가 아닌 static 중첩 클래스**는 **이진 이름 전체가 런처의 무늬에 맞을 때만** 돈다: `ShapesTest$StaticNested` 는 돌지 않는다(결과에도 baseline 목록에도 없다) · `AnimalTest$StaticNestedTest` 는 돌고 이름은 `zoo.AnimalTest::StaticNestedTest::sn()`(같은 `$` 가르기 규칙).
- Kotlin `companion object` 안의 `@BeforeAll @JvmStatic` 은 문제없이 돈다 · `@Timeout` 을 단 테스트의 이름도 같은 꼴이다.
- **결과 파일 1MiB**: 옛 꼴 XML 은 테스트마다 `<system-out>`(unique-id · display-name)을 실어 크다 — 매개변수 테스트 1,500건(원소 30개 배열)은 `passed`, 2,000건(원소 80개)은 올바른 풀이가 `incomplete` · `no_result`(README 의 문제를 쓰는 사람을 위한 안내 · 테스트는 더하지 않았다).
- **단언문**: 테스트의 JVM 에 `-ea` 가 없어 `assert` 로만 검사하는 테스트에서 틀린 답이 `passed` 였다 → 계약을 고쳤다(위 "JVM 옵션" · `TestJVM_단언문은_켜져_있어…`).
- **같은 패키지의 이름 가리기** → 받아들인 한계로 적고(아래 "한계") 그 안쪽(명시 import)을 테스트로 지킨다(`TestJVM_명시_import로_쓴…`).

### 확인하지 않은 것 · 하지 못한 것 (이 묶음)

- **컴파일 도중의 시간 초과**를 블랙박스로 만들지 않았다(컴파일러를 오래 붙잡는 입력은 힙을 먼저 다 쓴다 — 단위 `TestConclude_JVM의_끝의_차례` 로만 본다).
- 운영 서버(`.158`)의 시간 · 메모리(P7-4).
- JUnit 의 병렬 실행(`junit.jupiter.execution.parallel.enabled` — 설정 파일을 거절하므로 문제가 켤 길이 없다).

## Go (P7-5a · 12-23)

명세의 "12-23 덧붙임 — P7-5 의 착수 결정"과 설계 `docs/cross-cutting/plans/2026-11-27/design-practice-lab/p7-5a-go-design.md`(2판 — 불변식 I1 ~ I20 · 결과 읽기 R0 ~ R15 · 속이는 제출 C1 ~ C26). 테스트는 구현 전에 다른 워커가 설계에서 썼다(`f6e8a1f` · `c2b08b0`). 계약이 바뀐 세 곳(`"go"` 가 "모르는 이름"의 예였던 `internal/language/settings_test.go` · `internal/submission/language_rejection_test.go` · `internal/configuration/languages_test.go`)은 예를 `"cobol"` 로 바꿨다 — 그 시험이 보는 규칙은 그대로다.

### 정한 것 (구현은 이 표대로)

| 무엇 | 정한 것 | 근거 |
|---|---|---|
| 켜는 언어 · 이미지 | 이름 `go` · **`RUNNER_IMAGE_GO`(기본 `runner-go:1`)**. 켤 때 · 공백 · `/health` 의 `images` 는 다른 언어와 같은 규칙 | I18 |
| 작업 자리의 실행 | 언어 설정의 칸 **`RunsWorkspaceExecutables`** — 참이면 작업 볼륨에서 `noexec` 를 뺀다. 참인 언어는 Go 와 Rust(P7-5b). 옵션은 `workVolumeDriverOptions`(`internal/execution/execution.go`) 한 곳에서 만들고 볼륨 만들기(`DriverOpts`)와 마운트(`VolumeOptions.DriverConfig` — `Name: local`)가 같은 값을 쓴다. 다섯 언어의 옵션은 글자까지 그대로(`size=64m,mode=0755,uid=0,gid=0,nosuid,nodev,noexec`) · Go 는 `,noexec` 만 없다 | I1 · I2 · I3 · Q1 |
| 엔진이 다시 만드는 볼륨 | 마운트의 `DriverConfig` 로 같은 옵션의 tmpfs · 표지도 붙는다(그 전에는 엔진 기본 — `Options: null`) | I3 · I4 · §27 지적 7 |
| 나머지 격리 | 그대로(네트워크 없음 · 읽기 전용 루트 · `CapDrop ALL` · `no-new-privileges` · uid/gid 10001 · 512MiB · pids 128 · CPU 1.0 · `IpcMode none` · 64MiB · `nosuid,nodev` · `/work/src` 는 root 소유 읽기 전용) — 작업 자리에 쓴 실행 파일도 그 안 | I5 · I6 |
| 고정 명령 | `runner-go-test`(`images/go`): ⓪ 구운 캐시를 `/work/tmp/gocache` 에 링크로 펼침(`cp -rs` · `trim.txt` 새로 씀) ① `go test -count=1 -c -o /dev/null ./...`(컴파일 · 링크 · vet — 실행하지 않음) — 실패하면 표식 `/work/tmp/build-failed` 를 남기고 끝 ② `go test -count=1 -vet=off -json ./...` → `/work/tmp/result.json` · 패키지 수준의 출력 줄 끝 40줄 · 1MiB 를 넘으면 알림 줄 | I9 · Q3 |
| 환경 변수 | 언어 설정이 전부: `PATH`(`/usr/local/go/bin` 먼저) · `LANG` · `HOME` · `TMPDIR` · `GOCACHE=/work/tmp/gocache` · `GOTOOLCHAIN=local` · `GOPROXY=off` · `GOFLAGS=` · `GOWORK=off` · `GOENV=off` · `GOTELEMETRY=off` · `GOSUMDB=off` · `CGO_ENABLED=0` | I7 · 설계 3.1 (1) |
| 결과 읽기 | `verdict.ParseGoTestJSON`(`internal/verdict/go_test_json.go`) — 받은 바이트 전부를 줄로 가름(줄 길이 상한 없음) · 읽지 못한 줄 · `Package` 없는 줄(빌드 이벤트 밖) · 끝 없는 패키지 · 패키지의 끝이 없는 파일은 `no_result` · 테스트 없이 실패한 패키지가 하나라도 있으면 `no_result`(패키지마다) · 끝 없는 테스트는 `error` · 같은 이름의 끝 둘은 두 줄 그대로 · 상위와 하위를 모두 · 메시지는 `frame` 을 뺀 출력(통과에는 싣지 않음). 설계의 R0 · R1 과 다른 점(코드는 그대로): `encoding/json` 이라 줄 끝의 `\r` 을 받고 칸 이름의 대소문자를 가리지 않는다(`"action"` 도 `Action`) — `go` 는 그런 줄을 쓰지 않고, 그런 줄을 지을 수 있는 쪽은 결과 파일을 쓸 수 있는 테스트 단계의 코드뿐이라(L2 — 이미 무엇이든 쓸 수 있다) 판정에 해가 없다 | I11 · R0 ~ R15 |
| 테스트 이름 | `<패키지의 import 경로>::<조각>::…` — 조각마다 `\` → `\\` · `:` → `\:` | I12 · R14 |
| 종료 코드 | 본다(`ExitCodeLowers` 참) | I13 |
| 거절 | 마지막 조각이 `_test.go` 로 끝남 · `go.work` · `go.work.sum` · 폴더 조각 `vendor` · 테스트 쪽에 같은 경로가 없는 `go.mod`(같은 경로면 덮어쓰기) — 검사기 `rejected_by_go_runner` 와 같은 규칙 | I8 · Q2 |
| 시간 | 마감 = 실행의 시작 + `time_limit_seconds` + 10초(무변경) — 빌드 단계도 이 안 | I15 |

### 이미지 `images/go`

- 바탕 `golang:1.27-bookworm@sha256:d545147393d9f53226bb60624f0f53a6173493c9d3eb456ec800e15b9152036e` — **다중 아키텍처 목록(OCI image index)의 digest**(서버의 아키텍처 판이 받아진다). Go 1.27.5.
- 굽기: `warm/`(빈 꾸러미와 하위 테스트 하나) 곁에 표준 라이브러리 전부(`internal` · `vendor` · `cmd` 를 뺀 것)를 import 하는 `all_std.go` 를 만들어 `go test -json` · `go test -c` 로 한 번씩 → `/opt/go-cache`(약 164MiB). 이 PC 에서 만들기 약 32초 · 이미지 약 1GB.
- 펼치는 까닭(설계 0절 · 2절 (가) · (자)-6): 읽기 전용 캐시를 그대로 쓰면 소스의 수정 시각이 2초보다 오래될 때 모듈 색인을 캐시에 쓰려다 `setup failed`. 러너는 tar 의 시각을 실행 시작으로 넣으므로 운영에서는 거의 늘 그 경우다.

### 테스트 목록

| 파일 | 시험 | 불변식 |
|---|---|---|
| `internal/gocontract/go_test_json_test.go` · `testdata/*.jsonl` | 결과 읽기 R0 ~ R15(이름 · 차례 · 긴 줄 · 패닉 · 끝 없는 테스트 · 건너뜀 · 0개 · 패키지마다의 실패 · 읽지 못한 것 · 겹친 이름 · 여러 패키지) | I11 · I12 |
| `internal/gocontract/settings_test.go` · `configuration_test.go` | 언어 설정의 값 · `RunsWorkspaceExecutables` 가 Go · Rust 뿐 · 환경 변수 전부 · 끝의 차례 · `RUNNER_IMAGE_GO` | I1 · I7 · I13 · I14 · I18 |
| `internal/execution/volume_options_test.go` | 가짜 엔진으로 일곱 언어마다 `Run` — 볼륨의 `DriverOpts` 와 마운트의 `DriverConfig` 가 같고 글자가 맞음 | I1 · I2 · I3 |
| `internal/submission/go_rejection_test.go` | 거절과 이웃 이름의 짝 · 다른 언어에 걸리지 않음 | I8 |
| `blackbox/go_volume_test.go` | 실제 Docker 로 일곱 언어의 볼륨 옵션 · 엔진이 다시 만든 볼륨(Python · Go)의 옵션과 표지 | I2 · I3 · I4 |
| `blackbox/python_noexec_test.go` · `testdata/iso/noexec` | Python 의 `/work/tmp` 에서 실행할 수 없음(새 탐침) | I2 |
| `blackbox/go_isolation_test.go` · `testdata/go/iso/*` | 네트워크 · 쓰기 · uid · 능력 · 환경 · 프로세스 · 메모리 · 작업 자리의 실행 파일 | I5 · I6 · I7 |
| `blackbox/go_judge_test.go` | 모범 답안 · 시작 코드 · 이름 · 빌드 실패 · 빌드 단계에서 돌지 않음 · 빌드 도중 메모리 초과 · `tool_failed` · 결과의 꼴 · 거절 C1 ~ C4 · 덮어쓰기 C5 · 속이는 제출 C6 ~ C28 · 시간 마감 · 1MiB | I8 · I9 · I11 ~ I15 |
| `blackbox/go_image_test.go` | 러너를 거치지 않고 이미지의 고정 명령을 — 오래된 수정 시각 · 표준 라이브러리 · 오래된 캐시 | I16 |
| `blackbox/go_languages_test.go` | 켜지 않으면 422 · `/health` 의 `images.go` · 공백 | I18 |

### 받아들인 한계 (설계 4.2 — 명세 §26 · §28 의 범위)

L1 ~ L6 은 모두 "테스트와 풀이가 한 테스트 바이너리에서 돈다"(제출의 `init()` 은 플래그를 읽기 전에 돈다)에서 나온다 — 막으려면 테스트를 다른 프로세스 · 사용자로 돌려야 하는데 Go 의 `testing` 은 그 꼴을 주지 않는다.

| # | 한계 | 통과로 가는가 | 고정하는 시험 |
|---|---|---|---|
| L1 | 표식 바이트로 기대 목록 전부의 `--- PASS` + `PASS` 를 지어 찍고 `os.Exit(0)` | **간다**(judge `passed`) | C8 |
| L2 | 결과 파일을 직접 쓰기 | **간다**(judge `passed` — L1 과 같은 등급). ① `init()` 이 지은 파일을 결과 파일의 자리로 rename(`go` 는 고정 명령의 셸이 열어 둔 옛 파일에 계속 쓴다) + `os.Args` 에 `-test.run=^$`(테스트 0개 → 종료 0) → 늘 `passed`(이 PC 10/10) ② 표준 입출력을 끊은 자기 사본이 `go` 와 고정 명령이 모두 끝난 뒤에 rename + ①의 `-test.run=^$` → 러너가 꺼내기 전의 틈과 겨뤄 20번 가운데 18번 `passed` · 2번 `incomplete` · `no_tests`(러너가 먼저 꺼냄). 부모(`go`)를 죽이는 꼴은 종료 137 → `tool_failed` | C28(①) · C27 `TestGo_결과_파일을_고정_명령이…`(② — 판정이 `passed` · `no_tests` 가운데 하나인지만 · 빈도는 기록만) · C9 |
| L3 | `init()` 이 `os.Args` 에 `-test.run` · `-test.skip` · `-test.count` · `-test.v=false` | 혼자서는 가지 않는다(`missing_tests` · `duplicate_tests`) · L1 과 합치면 간다 | C17 ~ C20 |
| L4 | 테스트 단계의 코드가 펼친 캐시 · `$WORK` 를 바꿔 뒤 패키지를 흔듦 | 이 PC 에서 10번 모두 `no_result`(뒤 패키지들이 `[build failed]`) · 통과로 속이는 힘은 L1 과 같다 | C25 |
| L5 | 패키지의 `init()` 이 `os.Exit(0)` → 테스트 0개로 `pass` | judge 는 `missing_tests` · baseline 에서는 조용히 빠진다 | C24 · `mixed-exit-zero.jsonl` |
| L6 | `//go:linkname` · 어셈블리 · `syscall` | L1 과 같은 힘(linkname 은 실측하지 않음) | C22(어셈블리가 돈다) |
| L7 | 결과 파일이 1MiB 를 넘음 | 정직한 풀이도 `no_result` — 고정 명령이 알림 줄 | `TestGo_결과_파일이_1MiB를…` |
| L8 | 작업 자리의 실행 파일(`noexec` 를 뺌) | 가지 않는다 — 격리 안 | `TestGoIsolation_작업_자리의_실행_파일이…` |

### 결과 (2026-12-23 — 구현 뒤 · 이 PC · Docker 29.1.3 · runc)

- 단위 `go test ./internal/... ./cmd/... -count=1`: 최상위 통과 106 · 실패 0 · 건너뜀 0(하위 포함 통과 232). `go vet ./...` 통과. `gofmt -l .` 는 일부러 문법이 틀린 testdata(`blackbox/testdata/go/cheats/syntax-error/broken.go`) 하나만.
- 블랙박스(언어별로 나눠 — 위 "돌리는 법"): Go · 볼륨 · Python `noexec` 탐침 최상위 33 · 하위 45 통과(347초) / JVM 23 · 47(529초) / Node 16 · 25(74초) / 나머지(Python 과 틀) 65 · 137(372초). 실패 0 · 건너뜀 0. 끝난 뒤 `runner-*` · `gobb-*` 컨테이너 · 볼륨 0.
- `docker build --target test .`(PR 검사의 명령) 통과.
- 고장 내기: ① `workVolumeDriverOptions` 가 Go 에도 `noexec` 를 붙이게 → `TestRun_작업_볼륨의_옵션은…/go`(`o = …,noexec, want …nodev`) · `TestGo_모범_답안은…`(`incomplete` · `no_result` — 출력에 `fork/exec /work/tmp/go-build…/lru.test: permission denied`) · `TestGoIsolation_쓸_수_있는_곳은…`(`no_result`) 빨강. ② R10 을 실행 전체로 세게(`len(results) == 0`) → `TestParseGoTestJSON_테스트_없이_실패한_패키지가…/mixed-packages.jsonl` · `TestConclude_Go의_끝의_차례/…C23` · 블랙박스 `TestGo_패키지_둘_가운데…/C23`(`missing_tests`, want `no_result`) 빨강. 둘 다 되돌린 뒤 통과.

### 결과 (2026-12-23 다시 — 고친 뒤 · 이 PC · Docker 29.1.3 · runc)

- 고친 것: 끝 없는 테스트의 차례(R15 — 같은 이름이 다시 돌면 그 `run` 의 자리) · L2 의 실측(C27 · C28) · 아무것도 보지 못하던 setuid 사본 탐침을 뺌 · 벽시계의 위 끝에 기대던 단언(이미지 시험은 빌드 캐시의 링크 수 · 새 캐시 파일 수로 · 시간 상한은 "`timeout` 이고 15초 이상(마감 전에는 끊지 않음)"과 넉넉히 짧은 테스트의 통과만 · 위 끝은 두지 않음 · 마감의 값은 단위 `TestRunDeadline_…`) · C25 의 기대를 `no_result` 로(10번 모두).
- 단위 `go test ./internal/... ./cmd/... -count=1`: 최상위 통과 108 · 실패 0 · 건너뜀 0 · 하위 테스트 통과 232. `go vet ./...` 통과. `gofmt -l .` 는 `syntax-error/broken.go` 하나만.
- 블랙박스 Go · 볼륨 · Python `noexec` 탐침(`-run '^(TestGo|TestVolume|TestIsolation_work_tmp)'`): 최상위 34 · 하위 46 통과 · 실패 0 · 건너뜀 0(378초). C27 은 이번에 다섯 번 모두 `passed`(시험은 빈도를 보지 않는다). 끝난 뒤 `runner-*` · `gobb-*` 컨테이너 · 볼륨 · 이미지 0. 다른 언어의 블랙박스는 코드가 닿지 않아 다시 돌리지 않았다.
- 같은 날 앞선 한 번은 호스트가 메모리를 다 써(이 작업 밖의 프로세스 · load average 90 ~ 430) 엔진 호출이 기한을 넘겨 `engine_error` · `timeout` 으로 실패했다 — 판정의 결함이 아니라 엔진이 답하지 못한 것이고, 부하가 내려간 뒤 위의 결과로 모두 통과했다.
- `docker build --target test .` 통과.
- 고장 내기: ① R15 — 고친 `go_test_json.go` 를 되돌리면 `TestParseGoTestJSON_끝이_없는_테스트는_그_run의_차례로_맨_뒤에` 빨강(`A, B` — want `B, A`) ② 작업 볼륨 옵션에서 `nosuid` 를 빼면 `TestGoIsolation_쓸_수_있는_곳은…`(writes 의 마운트 탐침) 빨강 · 실행 파일 시험은 초록 그대로 ③ `preparationAllowance` 를 0 으로 → 시간 상한 시험 ① 이 5.2초에 timeout 으로 빨강 · 1초를 빼면 `TestRunDeadline_…` 빨강 ④ 구운 캐시가 빈 이미지 → 새 캐시 파일 939 · 고정 명령이 `trim.txt` 를 새로 쓰지 않는 이미지 → 링크 2 · 새 파일 664 로 `expectBakedCacheUsed` 빨강. 모두 되돌린 뒤 통과.

## Rust (P7-5b · 12-24)

설계 `docs/cross-cutting/plans/2026-11-27/design-practice-lab/p7-5c-rust-design.md`(결과 읽기 P1 ~ P9 · 거절 2.4 · 속이는 제출 1.5). 정한 것 — 고정 명령 · 환경 변수 · 거절 · 이름 · 받아들인 한계 — 은 README 의 "한 실행의 차례" · "거절하는 제출 파일 — Rust" · "받아들인 위험"에 적었다. 여기에는 그 밖의 것만 적는다.

- **결과 읽기**(`verdict.ParseRustTests` — `internal/verdict/rust_tests.go`): 결과 파일의 한 줄은 `{"kind":"start|test|end","target":…}` 이고 `test` 줄에 `name` · `exit_code` · `milliseconds` · `output`(base64)이 든다. JSON 이 아닌 줄 · 모르는 `kind` · 빈 `target` · 빈 `name` · `exit_code` 가 없는 줄 · base64 가 아닌 `output` · `start` 가 없는 바이너리의 줄 · `end` 가 없는 바이너리 · 빈 파일은 `no_result`(결과 전체를 버린다). 같은 이름은 두 줄 그대로(`duplicate_tests`). 완료 줄은 **줄의 머리**에서만 찾는다.
- **메시지**: `---- <이름> stdout ----` 다음 줄부터(없으면 출력 전체). `error` 는 앞에 러너의 한 줄(까닭 · 종료 코드)을 붙인다. 통과에는 싣지 않는다.
- **완료 줄은 사람이 읽는 글이다**: 이미지의 Rust 판을 올리며 그 글이 바뀌면 모든 테스트가 `error` 가 된다(거짓 통과가 아니다) — 판을 올릴 때 `TestRust_모범_답안은…` 이 먼저 빨강이 된다.

| 파일 | 시험 |
|---|---|
| `internal/verdict/rust_tests_test.go` | 종료 코드 · 완료 줄마다의 결과 · 메시지 · 읽지 못한 결과 · 같은 이름 · 0개 |
| `internal/submission/rust_rejection_test.go` | 거절과 이웃 이름의 짝 · 덮어쓰기 · 다른 언어에 걸리지 않음(검사기와 같은 경로 표) |
| `internal/submission/rust_boundary_test.go`(설계에서 씀) | 거절하는 이름마다 하나씩과 바로 옆의 이름 · 문제와 같은 경로 · `.cargo/` |
| `internal/rustcontract/settings_test.go` · `configuration_test.go`(설계에서 씀) | 언어 설정의 값 · 환경 변수의 목록 전부 · 다른 언어에 섞이지 않음 · 규칙이 겹치는 자리와 메시지 · 여러 바이너리의 이름 · 끝의 차례 · `RUNNER_IMAGE_RUST` 의 기본과 공백 |
| `internal/execution/rust_container_test.go`(설계에서 씀) | 컨테이너 만들기의 몸이 이미지 · 환경 변수 · 볼륨 말고는 일곱 언어에서 같음 |
| `internal/execution/core_limit_test.go` | 코어 한도가 모든 언어에서 1/1 |
| `internal/language/settings_test.go` · `internal/gocontract/settings_test.go` · `internal/execution/volume_options_test.go` · `blackbox/go_volume_test.go` | 일곱 언어의 표에 Rust 를 더함 |
| `blackbox/rust_judge_test.go` · `testdata/rust/*` | 모범 답안 · 시작 코드 · 비정상 종료 · 끝나는 꼴 · 속이는 제출 R1 ~ R11(R8 은 거절) · 덮어쓰기 · 격리 탐침(코어 한도 포함) · 켜는 언어 |
| `blackbox/rust_contract_test.go` · `testdata/rust/{honest,mistakes,endings,chatty,probes,trace-*}`(설계에서 씀) | 정직한 테스트의 꼴과 이름 · 틀린 답의 까닭 · 어떻게 끝나도 앞뒤의 테스트가 남음 · 많이 찍어도 `passed` · 빌드 실패 열 가지 · 거절하는 이름의 이웃 · 상한과 작업 자리의 실행 파일 · 다른 실행의 자취가 보이지 않음 · 시간 · 메모리 초과 뒤 남는 것 0 · 켜지 않은 언어 · 이미지 값의 공백 · Python 에 섞이지 않음 |

## 명세가 모호했던 곳과 이 테스트의 해석

- **tmpfs 작업 폴더 + 엔진 API 로 파일 넣기(§14)**: 실측 — `--tmpfs`(HostConfig.Tmpfs · `--mount type=tmpfs`)에는 archive API 로 넣을 수 없다(멈춘 컨테이너: "Could not find the file /work" · 읽기 전용 루트: "container rootfs is marked read-only" · 도는 컨테이너에 `--mount type=tmpfs`: 성공이라 답하지만 안에서 보이지 않음). tmpfs 를 쓰는 **볼륨**(local 드라이버 · `type=tmpfs`)은 **도는** 컨테이너에서만 보인다(멈추면 내용이 사라진다). 참조 구현은 "컨테이너를 대기 상태로 띄움 → archive 로 넣음 → exec 로 pytest → 결과를 archive 로 꺼냄 → 지움"으로 했다(exec 의 OOM 도 컨테이너의 `State.OOMKilled` 로 보인다). 테스트는 이 방법에 묶이지 않는다(HTTP 와 컨테이너 안의 실측만 본다).
- **tests 경로의 자리**: P0 의 "제출물 위에 `tests/` 를 그대로 덮는다"를 "`tests/` 안의 상대 경로가 실행 폴더의 루트에 놓인다"로 읽었다(두 문제의 테스트가 `from counted import …` · `import closed_interval` 처럼 루트 이름으로 부른다).
- **거절 이름의 깊이**: §14 는 `conftest.py` 만 "어느 깊이든"이라 했다 — 나머지 설정 파일 이름 · `*.pth` 도 어느 깊이든으로 정했다(하위 폴더의 `pytest.ini` 를 하나 시험한다).
- **실패 · 빠짐이 함께일 때**: §14 는 우선을 정하지 않았다 — 이름의 대조(incomplete)를 먼저 했다(그래서 수집 오류는 `incomplete`).
- **"응답은 64KB 이하"**: 응답 몸 전체가 아니라 `output` 칸(65,536바이트)으로 읽었다(메시지 4KB × 2,000개를 생각하면 몸 전체는 넘을 수 있다).
- **`/dev/mqueue`**: §2 "쓸 수 있는 곳은 작업 폴더뿐"과 어긋나는 실측 — 허용 목록에 두었다(메인의 판정이 필요하면 탐침의 `ALLOWED_EXTRA` 에서 빼고 구현이 막게 한다).
- **cgroup 탐침**: `memory.max` 등은 cgroup v2 · runc 를 전제한다 — gVisor(P9)에서는 다르게 보일 수 있다.

## 확인하지 않은 것 · 하지 못한 것

- gVisor(runsc)에서의 격리 시험(이 PC 에 없음 — P9).
- ~~지우기가 3번 실패하는 경우의 `leaked_containers` 증가와 ERROR 로그~~ → 12-01 가짜 엔진으로 본다(`TestEngineFault_지우기가_…`). "세 번"의 수 자체는 보지 않는다(1 이상 · ERROR 줄만).
- 최근 한 시간이 자정을 넘는 경우(§16) — 위 "§16 으로 더한 것"의 끝.
- SIGKILL 로 죽은 러너의 잠금이 풀리는가(SIGTERM 으로 내린 뒤 다시 뜨는 것만 본다).
- (§17) 내려갈 때 지우기가 **실패해 다시 하는** 중에 내려가는 기한이 끝나는 경우 — 러너가 내려가는 기한 · 지우기 한 번의 기한 · 다시 하는 간격을 테스트가 모르므로, 그 셋이 맞물리는 고장을 정할 수 없다(늦을 뿐 성공하는 지우기만 본다). README 의 `stop_grace_period` 와 함께 구현 워커가 단위 테스트로.
- (§17) 런타임 이름 묻기: "붙잡힌 실행이 **다른 실행**을 막지 않는다"는 보지 않는다 — 실행은 동시에 하나라 둘째는 늘 429 `busy` 다.
- 테스트별 시간 초과의 구분(§13 "테스트별 시간 초과를 구분해 보인다") — §14 · §15 의 응답 꼴에 칸이 없어 시험하지 않았다(LRU 의 conftest 처럼 문제가 스스로 걸면 `failed`).
- "LAN 주소에만 묶는다" — 테스트는 127.0.0.1 로만 띄운다.
- 하루의 경계(자정에 수가 0 이 되는가) · `RUNNER_DAILY_LIMIT` 의 기본값 500 · `/usage` 의 "최근 한 시간"의 경계.
- 이미지 이름이 `runner-python:test` 가 아닌 기본값(`runner-python:1`)으로 뜨는 것.
- 같은 프로세스 안의 조작(§13 ④ — 아래 한계).

## 한계 (막지 않는 것 — 명세 §15 가 받아들임)

- **Node(§28 — §15 와 같은 등급으로 "주인만 쓴다"의 전제 아래 받아들인다)**: 제출 코드가 결과 파일을 쓰고 부모(`node --test`)를 SIGKILL 하거나, 부모의 쓰기 자리에 맞춰 앞부분을 CDATA 로 감싸 이어 붙이면 지어낸 결과가 `passed` 로 읽힌다. `node:assert` 를 바꾸는 것도 막지 못한다. 그래서 이 길들도 "막힌다"를 테스트로 쓰지 않았다(`TestNode_속이는_제출은_passed가_되지_않는다` 는 단순한 꼴 — import 때 `process.exit(0)` · 결과를 쓰고 `process.exit(0)` — 만 본다).
- **baseline 에서는 결과에 아예 없는 테스트를 잡지 못한다**(§27): 읽는 쪽은 결과 안의 `<testcase>` 를 하나도 빠뜨리지 않지만, 도구가 결과에 싣지 않은 테스트는 기대 목록이 없는 baseline 에서 보이지 않는다 — judge 의 기대 목록 대조가 잡는다(Node 의 부모 테스트 · `after` 훅의 실패는 종료 코드로 `tool_failed` 가 잡는다).
- **TypeScript 의 타입 검사가 지키는 것은 테스트 파일이 보는 선언 타입까지다**: 풀이 안쪽의 타입 오류는 제출이 끌 수 있다(`// @ts-nocheck` · `// @ts-ignore` · `as any` · 구현을 `.js` 로 두고 `.d.ts` 로 선언 · `.d.ts` 안의 오류는 `skipLibCheck` 가 건너뛴다). 타입을 올바르게 쓰는 것 자체를 채점 기준으로 삼지 못한다.
- **문제의 테스트 파일 이름이 `-` 로 시작하면** Node 가 그 이름을 옵션으로 읽어 정직한 풀이도 실패한다(`bad option`) — 문제를 쓸 때 피한다(그런 문제는 baseline 이 통과하지 못해 드러난다).
- **빌드(tsc) 도중의 시간 초과는 블랙박스로 만들지 못해 단위(`TestConclude_끝의_차례`)로만 본다** — tsc 를 오래 붙잡는 입력은 512MiB 를 먼저 넘었다.
- **Java · Kotlin(P7-2b — §15 와 같은 등급으로 "주인만 쓴다"의 전제 아래 받아들인다)**: 제출 코드가 결과 파일(`TEST-junit-jupiter.xml`)을 직접 쓰고 `Runtime.halt(0)` 으로 끝내면 지어낸 결과가 `passed` 로 읽힌다(실측 — p7-probe 의 `java-cheat-forge`). 그래서 이 길은 "막힌다"를 테스트로 쓰지 않았다(`TestJVM_속이는_제출은_passed가_되지_않는다` 는 결과 없이 끝내기 · 온전한 이름이 같은 클래스 · `kotlin.*` 패키지만 본다). 빌드 실패의 표식도 테스트 단계의 코드가 지어낼 수 있다(Node 와 같다 — 고정 명령이 테스트 뒤에 지우고, 결과 파일이 있으면 결과대로 판정한다 — `passed` 를 얻는 길은 아니다).
- **JVM — 같은 패키지에 이름을 겹쳐 두는 제출**(§15 와 같은 등급 — 주인만 제출한다): 제출과 테스트를 한 번에 컴파일하므로, 테스트와 **같은 패키지**(보통 기본 패키지)에 둔 제출의 선언이 star import(`import org.junit.jupiter.api.*;` · `import kotlin.test.*`)와 기본 import(`java.lang` · `kotlin.*`)의 이름을 가린다 — 예: 제출의 `class Assertions { static void assertEquals(int, int) {} }` · `class Math { static int abs(int x) { return 0; } }` · Kotlin 최상위 `fun <T> assertEquals(…) {}` · `fun maxOf(a: Int, b: Int) = 0`. 틀린 답이 `passed` 가 될 수 있고(리뷰어의 재현 — judge 에서 `passed`), 정직한 풀이가 우연히 같은 이름(`List` · `Node`)을 두면 거짓 실패가 날 수 있다. 막히는 것은 **온전한 이름이 같은 클래스**(런처의 클래스 로더가 부모 먼저 — `org.junit.jupiter.api.Assertions` 를 제출해도 진짜가 돈다)와 테스트가 **명시 import**(Java 의 단일 타입 import · `import kotlin.test.assertEquals`)로 쓴 이름뿐이다. 그래서 star import 로 쓴 테스트가 뚫리는 것은 "막힌다"도 "막히지 않는다"도 테스트로 쓰지 않았고, 안쪽(명시 import 는 가려지지 않는다)만 `TestJVM_명시_import로_쓴_단언은_같은_패키지의_가짜에_가려지지_않는다` 가 지킨다. 문제를 쓰는 쪽의 줄임: 명시 import · 테스트를 다른 패키지에(README).
- **JVM 의 거절은 파일 이름만 본다**: 무늬가 아닌 파일 안의 테스트 클래스(`Helper.java` 안의 `class SneakyTest`)는 거절되지 않고 테스트로 돈다 — judge 의 기대 목록 대조(`unexpected_tests`)가 잡는다. 문제를 쓰는 쪽의 baseline 에는 제출이 없다.
- **JVM 의 이름이 겹치거나 어긋나는 꼴**: 매개변수 타입의 단순 이름이 같은 겹쳐 쓴 테스트 메서드는 둘 다 같은 이름(`same(Type)`)이라 `duplicate_tests` · 최상위 클래스의 이름에 `$` 가 들면(`Weird$Test`) 중첩처럼 읽힌다(`Weird::Test::…` — 묶음이 `Weird`). `private` · 값을 돌려주는 `@Test` 와 무늬 밖 이름의 테스트 클래스는 런처가 돌리지 않는다(결과에 없다 — baseline 의 목록에서 드러난다).
- **Go(P7-5a — §15 와 같은 등급으로 "주인만 쓴다"의 전제 아래 받아들인다)**: 위 "Go" 의 "받아들인 한계" L1 ~ L8. L1(표식으로 기대 목록 전부의 `--- PASS` 를 찍고 `os.Exit(0)`)은 judge 에서도 `passed` 다 — `TestGo_속이는_제출은…/C8` 이 이 동작을 고정한다(바뀌면 문서를 고친다).
- **§13 ④ 같은 프로세스 안에서 결과를 지어내는 코드**(풀이 모듈이 import 될 때 pytest 내부를 바꿈 · 결과 파일을 직접 쓰고 `os._exit` · `sys.modules` 바꾸기)는 **막지 못한다** — 테스트와 풀이가 한 프로세스에서 도는 한 구조의 한계이고 "주인만 쓴다"의 전제 아래 받아들인다. 그래서 이 길은 "막힌다"도 "막히지 않는다"도 테스트로 쓰지 않았다. 결과 파일 시험(깨짐 · 1MiB 초과 · 링크)은 이 한계를 막는 시험이 아니라 **러너가 이상한 결과 파일에 휘둘리지 않는지**(통과로 읽지 않는지)의 시험이다.
