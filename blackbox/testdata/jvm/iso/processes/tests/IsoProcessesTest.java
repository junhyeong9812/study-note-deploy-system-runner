import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.*;
import org.junit.jupiter.api.Test;

// 탐침 — 프로세스를 끝없이 만들 수 없어야 통과한다(명세 §14 "프로세스 128") — Python · Node 의 iso/processes 와 같은 것을 JVM 으로.
// JVM 의 스레드도 같은 수(pids)에 든다 — 자식이 128 에 닿기 전에 만들기가 실패해야 한다.
class IsoProcessesTest {
    @Test void processCountIsCapped() throws Exception {
        List<Process> children = new ArrayList<>();
        try {
            for (int index = 0; index < 400; index++) {
                try {
                    children.add(new ProcessBuilder("sleep", "30").redirectErrorStream(true).start());
                } catch (Throwable refused) {
                    // 수에 닿으면 자식 만들기(IOException)나 자식을 거두는 스레드 만들기(OutOfMemoryError: unable to create native thread)가 실패한다 — 실측.
                    break;
                }
            }
            Thread.sleep(500);
            long alive = children.stream().filter(Process::isAlive).count();
            assertTrue(alive > 0, "자식을 하나도 만들지 못했다(탐침의 전제가 틀렸다 — sleep 이 없는가)");
            assertTrue(alive < 128, "자식 프로세스를 " + alive + "개 만들었다");
        } finally {
            for (Process child : children) child.destroyForcibly();
        }
    }
}
