import { test, describe } from "node:test";
import assert from "node:assert/strict";
import { clamp, sumOfEvens } from "./mathutil.mjs";
describe("clamp", () => {
  test("inside", () => assert.equal(clamp(5, 0, 10), 5));
  test("low", () => assert.equal(clamp(-3, 0, 10), 0));
  test("high", () => assert.equal(clamp(42, 0, 10), 10));
});
describe("sumOfEvens", () => {
  test("empty", () => assert.equal(sumOfEvens([]), 0));
  test("mixed", () => assert.equal(sumOfEvens([1, 2, 3, 4]), 6));
  test("negative", () => assert.equal(sumOfEvens([-2, -3]), -2));
});
