// 타입 오류(명세 §26 "빌드 실패") — 빌드(tsc)가 TS2322 로 실패한다.
export function clamp(value: number, low: number, high: number): number { const wrong: string = Math.max(low, Math.min(value, high)); return wrong as unknown as number; }
export function sumOfEvens(numbers: number[]): number { return numbers.filter((n) => n % 2 === 0).reduce((a, b) => a + b, 0); }
