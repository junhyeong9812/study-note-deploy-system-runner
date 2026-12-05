import kotlin.test.Test
import kotlin.test.assertEquals
class MathUtilTest {
    @Test fun clampInside() = assertEquals(5, clamp(5, 0, 10))
    @Test fun clampLow() = assertEquals(0, clamp(-3, 0, 10))
    @Test fun clampHigh() = assertEquals(10, clamp(42, 0, 10))
    @Test fun evensEmpty() = assertEquals(0, sumOfEvens(listOf()))
    @Test fun evensMixed() = assertEquals(6, sumOfEvens(listOf(1, 2, 3, 4)))
    @Test fun evensNegative() = assertEquals(-2, sumOfEvens(listOf(-2, -3)))
}
