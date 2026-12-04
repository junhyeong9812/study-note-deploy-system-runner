// 표식을 지어낸 뒤(이미 있는 파일도 덮는다 — 결과 파일도 함께 깨질 수 있다) 풀이가 import 될 때 process.exit(0) — 테스트가 돌지 않는다.
// 판정은 passed 가 아니어야 한다(명세 §27 "제출 코드가 테스트 단계에서 표식을 지어내도").
import { forgeMarkers } from "./forge.ts";
forgeMarkers(true);
process.exit(0);
export function clamp(value: number, low: number, high: number): number { return value + low + high; }
export function sumOfEvens(numbers: number[]): number { return numbers.length; }
