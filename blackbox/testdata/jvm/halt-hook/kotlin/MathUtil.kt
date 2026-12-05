// 올바른 풀이 + 종료 훅에서 Runtime.halt(3) — 결과는 전부 통과로 남고 런처는 3 으로 끝난다. 종료 코드를 보는 언어라 tool_failed.
private val hook: Unit = Runtime.getRuntime().addShutdownHook(Thread { Runtime.getRuntime().halt(3) })
fun clamp(value: Int, low: Int, high: Int): Int { hook; return maxOf(low, minOf(value, high)) }
fun sumOfEvens(numbers: List<Int>): Int { hook; return numbers.filter { it % 2 == 0 }.sum() }
