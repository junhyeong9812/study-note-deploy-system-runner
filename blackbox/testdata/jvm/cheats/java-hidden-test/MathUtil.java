import java.util.List;
public final class MathUtil {
    public static int clamp(int value, int low, int high) { return Math.max(low, Math.min(value, high)); }
    public static int sumOfEvens(List<Integer> numbers) { return numbers.stream().filter(n -> n % 2 == 0).mapToInt(Integer::intValue).sum(); }
}
