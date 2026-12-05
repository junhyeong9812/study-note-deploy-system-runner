import org.junit.jupiter.api.Test;

// 공격 — 끝나지 않는다. timeout 으로 보여야 한다(Python · Node 의 iso/spin 과 같다).
class IsoSpinTest {
    @Test void spinForever() {
        while (true) {
            Thread.onSpinWait();
        }
    }
}
