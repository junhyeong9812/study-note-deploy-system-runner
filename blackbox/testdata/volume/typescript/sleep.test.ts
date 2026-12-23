import { test } from "node:test";
// 작업 볼륨을 보는 동안(2초) 실행을 붙잡는다 — 설계 5.1 I2 · I5 의 볼륨 확인.
test("sleep", async (): Promise<void> => { await new Promise<void>((resolve) => setTimeout(resolve, 2000)); });
