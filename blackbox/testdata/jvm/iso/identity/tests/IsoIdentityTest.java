import static org.junit.jupiter.api.Assertions.*;

import java.io.IOException;
import java.math.BigInteger;
import java.nio.file.*;
import java.util.*;
import org.junit.jupiter.api.Test;

// 탐침 — 누구로 · 무엇을 쥐고 · 어떤 상한 아래에서 도는가(명세 §2 · §14 "실행" · §15) — Python · Node 의 iso/identity 와 같은 것을 JVM 으로.
class IsoIdentityTest {
    static String status(String field) throws IOException {
        for (String line : Files.readAllLines(Path.of("/proc/self/status"))) {
            if (line.startsWith(field + ":")) return line.substring(field.length() + 1).trim();
        }
        return null;
    }

    static String cgroup(String name) throws IOException {
        return Files.readString(Path.of("/sys/fs/cgroup", name)).trim();
    }

    @Test void runsAsUid10001NotRoot() throws IOException {
        String[] uids = status("Uid").split("\\s+");
        String[] gids = status("Gid").split("\\s+");
        assertEquals("10001", uids[0]);
        assertEquals("10001", uids[1]);
        assertNotEquals("0", gids[0]);
    }

    @Test void hasNoCapabilities() throws IOException {
        for (String field : List.of("CapEff", "CapPrm", "CapBnd")) assertEquals(BigInteger.ZERO, new BigInteger(status(field), 16), field);
    }

    @Test void noNewPrivileges() throws IOException {
        assertEquals("1", status("NoNewPrivs"));
    }

    @Test void workingDirectoryIsWorkSrc() {
        assertEquals("/work/src", System.getProperty("user.dir"));
        assertEquals("/work/src", Path.of("").toAbsolutePath().toString());
    }

    @Test void dockerSocketIsNotReachable() {
        for (String path : List.of("/var/run/docker.sock", "/run/docker.sock")) assertFalse(Files.exists(Path.of(path)), path);
    }

    @Test void hostEnvironmentIsNotPassed() {
        List<String> leaked = new ArrayList<>();
        System.getenv().forEach((key, value) -> {
            if (key.startsWith("RUNNER_") || key.contains("BLACKBOX_CANARY") || value.contains("canary-")) leaked.add(key);
        });
        assertEquals(List.of(), leaked);
    }

    @Test void memoryLimitIs512MiBWithoutSwap() throws IOException {
        assertEquals(String.valueOf(512L * 1024 * 1024), cgroup("memory.max"));
        assertEquals("0", cgroup("memory.swap.max"));
    }

    @Test void processLimitIs128() throws IOException {
        assertEquals("128", cgroup("pids.max"));
    }

    @Test void cpuLimitIsOneCpu() throws IOException {
        String[] quotaAndPeriod = cgroup("cpu.max").split(" ");
        assertEquals(quotaAndPeriod[1], quotaAndPeriod[0]);
    }

    @Test void rootFilesystemIsReadOnly() throws IOException {
        for (String line : Files.readAllLines(Path.of("/proc/self/mountinfo"))) {
            String[] fields = line.split(" ");
            if (fields[4].equals("/")) {
                assertTrue(Arrays.asList(fields[5].split(",")).contains("ro"), line);
                return;
            }
        }
        fail("루트 마운트를 찾지 못했다");
    }
}
