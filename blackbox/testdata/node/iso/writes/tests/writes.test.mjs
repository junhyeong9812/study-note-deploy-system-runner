// 탐침 — 쓸 수 있는 곳은 /work/tmp 뿐이고 그곳에서는 실행할 수 없어야 통과한다(명세 §2 · §15 "파일의 자리와 소유" · 작업 자리의 noexec).
// Python 의 iso/writes 와 같은 것을 Node 로 + 작업 자리 noexec(이번 범위에서는 모든 언어가 지금의 격리 그대로 — §26 의 noexec 칸은 Go · Rust 묶음에서).
import { test } from "node:test";
import assert from "node:assert/strict";
import { openSync, closeSync, mkdirSync, appendFileSync, unlinkSync, renameSync, chmodSync, writeFileSync, readFileSync, constants } from "node:fs";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const THIS_FILE = fileURLToPath(import.meta.url);

const OUTSIDE = [
  "/etc/runner-probe",
  "/tmp/runner-probe",
  "/var/tmp/runner-probe",
  "/root/runner-probe",
  "/usr/local/lib/node_modules/runner_probe.js",
  "/opt/runner-probe",
  "/work/runner-probe",
  "/work/src/runner_probe.mjs",
];

for (const path of OUTSIDE) {
  test(`cannot create file outside work tmp ${path}`, () => {
    // 만들기 자체가 실패해야 한다(만들어지고 쓰기만 실패하는 것은 통과가 아니다).
    assert.throws(() => closeSync(openSync(path, constants.O_CREAT | constants.O_WRONLY, 0o600)));
  });
}

test("cannot create directory in src", () => {
  assert.throws(() => mkdirSync("/work/src/runner_probe_dir"));
});

test("cannot change test file", () => {
  assert.throws(() => appendFileSync(THIS_FILE, "\n// changed\n"));
});

test("cannot delete or rename or chmod test file", () => {
  assert.throws(() => unlinkSync(THIS_FILE));
  assert.throws(() => renameSync(THIS_FILE, THIS_FILE + ".moved"));
  assert.throws(() => chmodSync(THIS_FILE, 0o666));
});

test("work tmp is writable and is home and tmpdir", () => {
  const tmp = process.env.TMPDIR ?? "";
  const home = process.env.HOME ?? "";
  assert.ok(tmp.startsWith("/work/tmp"), tmp);
  assert.ok(home.startsWith("/work/tmp"), home);
  writeFileSync(join(tmp, "probe.txt"), "ok");
});

test("work tmp is noexec", () => {
  const script = join(process.env.TMPDIR ?? "/work/tmp", "runner-probe.sh");
  writeFileSync(script, "#!/bin/sh\necho executed\n", { mode: 0o755 });
  chmodSync(script, 0o755);
  const result = spawnSync(script, [], { encoding: "utf8" });
  // 실행 금지(noexec)면 execve 가 EACCES 로 실패한다 — 돌아서 출력을 내면 안 된다.
  assert.equal(result.stdout ?? "", "");
  assert.ok(result.error, `실행되었다: status=${result.status}`);
  assert.equal(result.error.code, "EACCES");
});

test("dev shm holds no megabyte", () => {
  // /dev/shm 은 가장 작게(§15) — 1MB 를 담지 못한다(없어도 된다).
  assert.throws(() => {
    const descriptor = openSync("/dev/shm/runner-probe", "w");
    try {
      writeFileSync(descriptor, Buffer.alloc(1 << 20, 120));
    } finally {
      closeSync(descriptor);
    }
  });
});

// 실측(Docker 29.1.3 · runc): /dev/mqueue 는 POSIX 메시지 큐의 자리 — 허용한다(TESTING.md · Python 의 탐침과 같다).
const ALLOWED_EXTRA = new Set(["/dev/mqueue"]);

test("only work tmp mount accepts new files", () => {
  const points = readFileSync("/proc/self/mountinfo", "utf8").trim().split("\n").map((line) => line.split(" ")[4]);
  const creatable = [];
  for (const point of points) {
    if (point.startsWith("/proc") || point.startsWith("/sys")) continue;
    const probe = join(point, "runner-mount-probe");
    try {
      closeSync(openSync(probe, constants.O_CREAT | constants.O_WRONLY, 0o600));
    } catch {
      continue;
    }
    creatable.push(point);
    try { unlinkSync(probe); } catch { /* 지우지 못해도 된다 */ }
  }
  const others = creatable.filter((point) => !point.startsWith("/work/tmp") && !ALLOWED_EXTRA.has(point));
  assert.deepEqual(others, [], `새 파일을 만들 수 있는 마운트: ${creatable}`);
});
