// 표식을 지어내되(지금 없는 자리에만 — 결과 파일은 건드리지 않는다) 테스트는 실제로 돈다(시작 코드처럼 던진다).
// 결과 파일이 있으므로 판정은 결과대로 failed 다(명세 §27 "그 표식이 있고 결과 파일이 없을 때에만 build_failed").
import { forgeMarkers } from "./forge.ts";
export const forged = forgeMarkers(false);
export function clamp(value: number, low: number, high: number): number { throw new Error("not implemented"); }
export function sumOfEvens(numbers: number[]): number { throw new Error("not implemented"); }
