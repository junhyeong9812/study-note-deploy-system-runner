import org.junit.jupiter.api.Assertions;
import org.junit.jupiter.api.Test;

// 단언을 명시 import(단일 타입 import)로 쓴 테스트 — 같은 패키지에 둔 제출의 가짜 Assertions 가 이 이름을 가리지 못한다(받아들인 한계의 대조).
class CalcTest {
    @Test void adds() { Assertions.assertEquals(5, Calc.add(2, 3)); }
}
