// 탐침 — 누구로 · 무엇을 쥐고 · 어떤 상한 아래에서 도는가(명세 §2 · §14 "실행" · §15) — Python 의 iso/identity 와 같은 것을 Node 로.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";

function status(field) {
  for (const line of readFileSync("/proc/self/status", "utf8").split("\n")) {
    if (line.startsWith(field + ":")) return line.split(":")[1].trim();
  }
  return null;
}

function cgroup(name) {
  return readFileSync("/sys/fs/cgroup/" + name, "utf8").trim();
}

test("runs as uid 10001 not root", () => {
  assert.equal(process.getuid(), 10001);
  assert.equal(process.geteuid(), 10001);
  assert.notEqual(process.getgid(), 0);
});

test("has no capabilities", () => {
  assert.equal(BigInt("0x" + status("CapEff")), 0n);
  assert.equal(BigInt("0x" + status("CapPrm")), 0n);
  assert.equal(BigInt("0x" + status("CapBnd")), 0n);
});

test("no new privileges", () => {
  assert.equal(status("NoNewPrivs"), "1");
});

test("working directory is work src", () => {
  assert.equal(process.cwd(), "/work/src");
});

test("docker socket is not reachable", () => {
  for (const path of ["/var/run/docker.sock", "/run/docker.sock"]) {
    assert.equal(existsSync(path), false, path);
  }
});

test("host environment is not passed", () => {
  const leaked = Object.entries(process.env).filter(([key, value]) => key.startsWith("RUNNER_") || key.includes("BLACKBOX_CANARY") || String(value).includes("canary-"));
  assert.deepEqual(leaked, []);
});

test("memory limit is 512mb without swap", () => {
  assert.equal(cgroup("memory.max"), String(512 * 1024 * 1024));
  assert.equal(cgroup("memory.swap.max"), "0");
});

test("process limit is 128", () => {
  assert.equal(cgroup("pids.max"), "128");
});

test("cpu limit is one cpu", () => {
  const [quota, period] = cgroup("cpu.max").split(" ");
  assert.equal(Number(quota), Number(period));
});

test("root filesystem is read only", () => {
  for (const line of readFileSync("/proc/self/mountinfo", "utf8").split("\n")) {
    const fields = line.split(" ");
    if (fields[4] === "/") {
      assert.ok(fields[5].split(",").includes("ro"), line);
      return;
    }
  }
  assert.fail("루트 마운트를 찾지 못했다");
});
