// 이름의 겹침(명세 §27 "다른 언어는 한 실행 안에서 겹치지 않는 이름") — 서로 다른 describe 아래의 같은 이름 · 중첩된 describe.
import { test, describe } from "node:test";
describe("outer", () => {
  describe("inner", () => {
    test("works", () => {});
  });
  test("works", () => {});
});
describe("other", () => {
  test("works", () => {});
});
