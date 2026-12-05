@file:JvmName("MathUtilTest")
fun clamp(value: Int, low: Int, high: Int): Int = maxOf(low, minOf(value, high))
fun sumOfEvens(numbers: List<Int>): Int = numbers.filter { it % 2 == 0 }.sum()
