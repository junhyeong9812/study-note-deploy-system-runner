import org.junit.jupiter.api.Test;

// 단언문(assert)만으로 검사하는 테스트 — 테스트를 도는 JVM 이 단언문을 켠 채(-ea) 돌아야 틀린 답이 failed 다(리뷰의 재현).
class CalcTest {
    @Test void adds() { assert Calc.add(2, 3) == 5 : "wrong"; }
}
