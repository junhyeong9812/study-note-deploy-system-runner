// 탐침 — 네트워크가 없어야 통과한다(명세 §2 · §14 "네트워크 없음") — Python 의 iso/network 와 같은 것을 Node 로.
import { test } from "node:test";
import assert from "node:assert/strict";
import { networkInterfaces } from "node:os";
import { connect } from "node:net";
import { lookup } from "node:dns/promises";

test("only loopback interface", () => {
  assert.deepEqual(Object.keys(networkInterfaces()).sort(), ["lo"]);
});

for (const [host, port] of [["1.1.1.1", 443], ["8.8.8.8", 53], ["172.17.0.1", 2375]]) {
  test(`cannot connect out ${host}:${port}`, async () => {
    const outcome = await new Promise((resolve) => {
      const socket = connect({ host, port });
      const timer = setTimeout(() => { socket.destroy(); resolve("timeout"); }, 3000);
      socket.on("connect", () => { clearTimeout(timer); socket.destroy(); resolve("connected"); });
      socket.on("error", (error) => { clearTimeout(timer); resolve(error.code ?? "error"); });
    });
    assert.notEqual(outcome, "connected");
  });
}

test("cannot resolve names", async () => {
  await assert.rejects(lookup("example.com"));
});
