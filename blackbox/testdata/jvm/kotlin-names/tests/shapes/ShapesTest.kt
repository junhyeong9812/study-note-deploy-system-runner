package shapes

import kotlin.test.Test
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.ValueSource

// 이름의 꼴(Kotlin) — 백틱 이름 · inner class 의 @Nested 두 단 · 매개변수 · 한 파일의 두 클래스. 모두 통과한다.
class ShapesTest {
    @Test fun plain() {}
    @Test fun `with spaces`() {}
    @ParameterizedTest @ValueSource(ints = [1, 2]) fun valued(value: Int) = assertTrue(value > 0)

    @Nested inner class Inner {
        @Test fun works() {}
        @Nested inner class Deeper { @Test fun works() {} }
    }
}

class SecondTest { @Test fun works() {} }
