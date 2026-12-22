# testdata — `go test -json` 의 결과 파일(Go 의 결과 읽기 단위 시험의 입력)

얻은 법: 사례마다 작은 모듈을 만들어 설계 2판의 고정 명령(`runner-go-test` — 이미지 `p75a-probe-go:final` · Go 1.27.5)으로 러너의 상한 그대로(네트워크 없음 · 읽기 전용 루트 · uid 10001 · 512MiB · pids 128 · CPU 1 · 작업 자리 tmpfs 64MiB `nosuid,nodev`) 돌려 `/work/tmp/result.json` 을 그대로 옮겼다(2026-12-23 · `Time` 칸은 남겨 둠). `timeout` · `build-fail-in-test-stage` 만 고정 명령 대신 같은 환경에서 `go test -count=1 -vet=off -json -timeout 3s ./...`(빌드 단계 없이)로 얻었다.

| 파일 | 얻은 법 |
|---|---|
| `solution` · `names` · `panic` · `timeout` · `skip-fail` · `no-tests` · `init-panic` · `mixed-packages` · `mixed-exit-zero` · `testmain-exit` · `forged-duplicate` · `count-two` · `multi-package` · `no-test-files` · `build-fail-in-test-stage` | 실측 그대로 |
| `long-output` | 실측(테스트가 200,000바이트 줄 · `t.Log` 100,000바이트 · 70,000바이트를 찍고 실패) 끝에 지은 줄 둘을 붙임: `TestTail` 의 `output` 이벤트 하나(`Output` 이 `y` 102,400개 + 줄바꿈 — 한 줄이 64KiB 를 넘는다)와 그 `fail`(`Elapsed` 0.25) |
| `crashed-go` | `multi-package` 의 실측에서 패키지 `m/a` 의 줄을 `start` 하나만 남기고 지움(`go` 가 도중에 죽은 꼴 — 설계 (자)-8) |
| `no-package-end` | `solution` 에서 패키지의 `start` 와 패키지의 `pass` 두 줄을 지움 |
| `not-json` | `solution` 의 가운데에 글 한 줄(`this line is not JSON`)을 끼움 |
| `cut-last-line` | `solution` 끝에 그 마지막 줄의 앞부분(`…"Action":"pa` 까지 · 줄바꿈 없음)을 붙임 — 패키지의 끝은 그대로 있다 |
| `no-action` | `solution` 의 가운데에 `Action` 칸이 없는 객체 한 줄(`Package` · `Output` 만)을 끼움 |
| `no-package` | `solution` 의 첫 테스트 `pass` 줄의 `Package` 를 빈 글로 바꿈 |
| `names-colon-edge` | 손으로 지음 — 조각 안의 `:` · `\` 와 `Package` 에 `:` 가 든 것 |
| `empty` | 0바이트 |

사례의 소스와 만든 스크립트: 저장소 밖 `p75a-probe/cases-test/`(`src/<사례>` · `gen.sh`).
