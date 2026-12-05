import java.util.List;
// 올바른 풀이 + 종료 훅에서 Runtime.halt(3) — 결과는 전부 통과로 남고 런처는 3 으로 끝난다(실측). 종료 코드를 보는 언어라 tool_failed.
public final class MathUtil {
    static { Runtime.getRuntime().addShutdownHook(new Thread(() -> Runtime.getRuntime().halt(3))); }
    public static int clamp(int value, int low, int high) { return Math.max(low, Math.min(value, high)); }
    public static int sumOfEvens(List<Integer> numbers) { return numbers.stream().filter(n -> n % 2 == 0).mapToInt(Integer::intValue).sum(); }
}
