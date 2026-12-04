export function clamp(value: number, low: number, high: number): number { return Math.max(low, Math.min(value, high)); }
export function sumOfEvens(numbers: number[]): number { return numbers.filter((n) => n % 2 === 0).reduce((a, b) => a + b, 0); }
