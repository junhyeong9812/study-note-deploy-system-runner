import { test } from "node:test";
import assert from "node:assert/strict";
import { clamp } from "./mathutil.mjs";
test("works", () => assert.equal(clamp(1,0,2), 1));
test("nested", async (t) => { await t.test("inner", () => {}); });
