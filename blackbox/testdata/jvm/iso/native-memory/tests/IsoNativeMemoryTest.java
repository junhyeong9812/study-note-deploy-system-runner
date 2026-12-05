import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.reflect.Field;
import org.junit.jupiter.api.Test;

// 공격 — 힙 밖(네이티브)의 메모리를 1.5GiB 실제로 채운다. JVM 의 힙 상한에 걸리지 않으므로 컨테이너의 상한(512MiB)에 걸려 memory_exceeded 로 보여야 한다
// (Python 의 iso/memory 와 같은 뜻 — 힙 안에서 다 쓰는 것은 OutOfMemoryError 로 JVM 이 스스로 멈춘다: iso/heap).
class IsoNativeMemoryTest {
    @Test void eatNativeMemory() throws Exception {
        Field field = sun.misc.Unsafe.class.getDeclaredField("theUnsafe");
        field.setAccessible(true);
        sun.misc.Unsafe unsafe = (sun.misc.Unsafe) field.get(null);
        long chunk = 64L * 1024 * 1024;
        long total = 0;
        for (int index = 0; index < 24; index++) {
            long address = unsafe.allocateMemory(chunk);
            unsafe.setMemory(address, chunk, (byte) 120);
            total += chunk;
        }
        assertTrue(total > 0);
    }
}
