// 틀린 풀이 — 빈 목록의 합을 1 로 낸다.
export function sumOfEvens(numbers) { return numbers.length === 0 ? 1 : numbers.filter((n) => n % 2 === 0).reduce((a, b) => a + b, 0); }
