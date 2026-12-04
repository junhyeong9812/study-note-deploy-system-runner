export function clamp(value, low, high) { return Math.max(low, Math.min(value, high)); }
export function sumOfEvens(numbers) { return numbers.filter((n) => n % 2 === 0).reduce((a, b) => a + b, 0); }
