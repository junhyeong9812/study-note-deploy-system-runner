import org.junit.jupiter.api.Test;
// 작업 볼륨을 보는 동안(2초) 실행을 붙잡는다 — 설계 5.1 I2 · I5 의 볼륨 확인.
class SleepTest {
    @Test void sleeps() throws InterruptedException { Thread.sleep(2000); }
}
