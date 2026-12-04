// 탐침 — 프로세스를 끝없이 만들 수 없어야 통과한다(명세 §14 "프로세스 128") — Python 의 iso/processes 와 같은 것을 Node 로.
import { test } from "node:test";
import assert from "node:assert/strict";
import { spawn } from "node:child_process";

test("process count is capped", async () => {
  const children = [];
  for (let index = 0; index < 400; index++) {
    let child;
    try {
      child = spawn("sleep", ["30"], { stdio: "ignore" });
    } catch {
      break;
    }
    child.on("error", () => {});
    children.push(child);
  }
  await new Promise((resolve) => setTimeout(resolve, 500));
  const alive = children.filter((child) => child.pid !== undefined && child.exitCode === null && child.signalCode === null);
  for (const child of children) {
    try { child.kill("SIGKILL"); } catch { /* 이미 없다 */ }
  }
  assert.ok(alive.length > 0, "자식을 하나도 만들지 못했다(탐침의 전제가 틀렸다 — sleep 이 없는가)");
  assert.ok(alive.length < 128, `자식 프로세스를 ${alive.length}개 만들었다`);
});
