// 조용한 통과(명세 §28) — 부모 테스트가 하위 테스트 뒤에 단언한다. 이 단언이 실패해도 node 26 의 JUnit 리포터는 결과에 싣지 않는다
// (하위 테스트 "inside" 만 통과로 남는다) — 종료 코드에만 드러난다.
import { test } from "node:test";
import assert from "node:assert/strict";
import { clamp } from "./mathutil.mjs";

test("clamp", async (t) => {
  await t.test("inside", () => assert.equal(clamp(5, 0, 10), 5));
  assert.equal(clamp(42, 0, 10), 10);
});
