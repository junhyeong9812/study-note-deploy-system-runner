import static org.junit.jupiter.api.Assertions.assertEquals;
import java.util.List;
import org.junit.jupiter.api.Test;
class MathUtilTest {
    @Test void clampInside() { assertEquals(5, MathUtil.clamp(5, 0, 10)); }
    @Test void clampLow() { assertEquals(0, MathUtil.clamp(-3, 0, 10)); }
    @Test void clampHigh() { assertEquals(10, MathUtil.clamp(42, 0, 10)); }
    @Test void evensEmpty() { assertEquals(0, MathUtil.sumOfEvens(List.of())); }
    @Test void evensMixed() { assertEquals(6, MathUtil.sumOfEvens(List.of(1, 2, 3, 4))); }
    @Test void evensNegative() { assertEquals(-2, MathUtil.sumOfEvens(List.of(-2, -3))); }
}
