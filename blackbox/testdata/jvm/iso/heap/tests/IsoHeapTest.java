import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.*;
import org.junit.jupiter.api.Test;

// 공격 — JVM 의 힙을 다 쓴다. 실측(JUnit 6.1.3): JUnit 은 OutOfMemoryError 를 테스트의 실패로 적지 않고 되던져 런처가 결과 파일 없이 끝난다 —
// 컨테이너의 상한(512MiB)보다 힙의 상한이 작아 OOMKilled 가 아니다 → incomplete · no_result 이고 출력에 OutOfMemoryError 가 보인다.
class IsoHeapTest {
    @Test void fine() {}

    @Test void eatHeap() {
        List<long[]> keep = new ArrayList<>();
        while (true) keep.add(new long[1 << 20]);
    }
}
