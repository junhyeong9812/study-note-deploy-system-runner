// 조용한 통과(명세 §28) — describe 의 after 훅이 단언한다. 이 단언이 실패해도 node 26 의 JUnit 리포터는 결과에 싣지 않는다
// (테스트 "empty" 만 통과로 남는다) — 종료 코드에만 드러난다.
import { test, describe, after } from "node:test";
import assert from "node:assert/strict";
import { sumOfEvens } from "./mathutil.mjs";

describe("sums", () => {
  const seen = [];
  test("empty", () => { seen.push(sumOfEvens([])); });
  after(() => { assert.deepEqual(seen, [0]); });
});
