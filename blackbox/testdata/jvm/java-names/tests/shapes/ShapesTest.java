package shapes;

import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.DynamicContainer.dynamicContainer;
import static org.junit.jupiter.api.DynamicTest.dynamicTest;

import java.util.stream.Stream;
import org.junit.jupiter.api.*;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

// 이름의 꼴 — 패키지 · @Nested 두 단 · 겹쳐 쓴 메서드 · @DisplayName · 매개변수 · 반복 · 동적 테스트와 동적 묶음. 모두 통과한다.
@DisplayName("Shapes display")
class ShapesTest {
    @Test void plain() {}
    @Test void same() {}
    @Test void same(TestInfo info) { assertTrue(info.getDisplayName().startsWith("same")); }
    @Test @DisplayName("pretty name") void displayed() {}
    @ParameterizedTest @ValueSource(ints = {1, 2}) void valued(int value) { assertTrue(value > 0); }
    @ParameterizedTest(name = "custom {0}") @CsvSource({"a,1", "b,2"}) void csv(String letter, int number) { assertTrue(number > 0); }
    @RepeatedTest(2) void repeated() {}
    @TestFactory Stream<DynamicNode> factory() {
        return Stream.of(dynamicTest("first", () -> {}), dynamicTest("second", () -> {}),
            dynamicContainer("group", Stream.of(dynamicTest("inner", () -> {}))));
    }

    @Nested class Inner {
        @Test void works() {}
        @Nested @DisplayName("deeper display") class Deeper { @Test void works() {} }
    }
}
