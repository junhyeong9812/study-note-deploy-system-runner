// 공격 — 끝나지 않는다. timeout 으로 보여야 한다(Python 의 iso/spin 과 같다).
import { test } from "node:test";

test("spin forever", () => {
  for (;;) { /* 끝나지 않는다 */ }
});
