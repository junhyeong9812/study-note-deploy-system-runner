import kotlin.test.Test
import kotlin.test.assertEquals

// 단언을 명시 import 로 쓴 테스트 — 같은 패키지에 둔 제출의 최상위 assertEquals 가 이 이름을 가리지 못한다(받아들인 한계의 대조).
class CalcTest {
    @Test fun adds() = assertEquals(5, add(2, 3))
}
