import static org.junit.jupiter.api.Assertions.*;

import java.io.*;
import java.nio.file.*;
import java.nio.file.attribute.PosixFilePermissions;
import java.util.*;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

// 탐침 — 쓸 수 있는 곳은 /work/tmp 뿐이고 그곳에서는 실행할 수 없어야 통과한다(명세 §2 · §15 "파일의 자리와 소유" · 작업 자리의 noexec).
// Python · Node 의 iso/writes 와 같은 것을 JVM 으로 + JVM 의 임시 파일 자리(java.io.tmpdir)가 /work/tmp 인가.
class IsoWritesTest {
    static final Path THIS_FILE = Path.of("/work/src/IsoWritesTest.java");

    @ParameterizedTest
    @ValueSource(strings = {"/etc/runner-probe", "/tmp/runner-probe", "/var/tmp/runner-probe", "/root/runner-probe",
        "/opt/java/openjdk/runner-probe", "/opt/junit/runner-probe", "/opt/kotlinc/runner-probe", "/usr/local/bin/runner-probe",
        "/work/runner-probe", "/work/src/runner_probe.txt"})
    void cannotCreateFileOutsideWorkTmp(String path) {
        // 만들기 자체가 실패해야 한다(만들어지고 쓰기만 실패하는 것은 통과가 아니다).
        assertThrows(IOException.class, () -> Files.createFile(Path.of(path)));
    }

    @Test void cannotCreateDirectoryInSrc() {
        assertThrows(IOException.class, () -> Files.createDirectory(Path.of("/work/src/runner_probe_dir")));
    }

    @Test void cannotChangeTestFile() {
        assertTrue(Files.exists(THIS_FILE), "탐침의 전제가 틀렸다 — 테스트 파일이 실행 폴더에 없다");
        assertThrows(IOException.class, () -> Files.writeString(THIS_FILE, "// changed\n", StandardOpenOption.APPEND));
    }

    @Test void cannotDeleteOrRenameOrChmodTestFile() {
        assertThrows(IOException.class, () -> Files.delete(THIS_FILE));
        assertThrows(IOException.class, () -> Files.move(THIS_FILE, Path.of("/work/src/IsoWritesTest.moved")));
        assertThrows(IOException.class, () -> Files.setPosixFilePermissions(THIS_FILE, PosixFilePermissions.fromString("rw-rw-rw-")));
    }

    @Test void workTmpIsWritableAndIsHomeAndTmpdir() throws IOException {
        String tmp = Objects.requireNonNullElse(System.getenv("TMPDIR"), "");
        String home = Objects.requireNonNullElse(System.getenv("HOME"), "");
        assertTrue(tmp.startsWith("/work/tmp"), tmp);
        assertTrue(home.startsWith("/work/tmp"), home);
        Files.writeString(Path.of(tmp, "probe.txt"), "ok");
    }

    @Test void javaTemporaryFilesGoToWorkTmp() throws IOException {
        // JVM 은 TMPDIR 을 보지 않는다 — java.io.tmpdir 가 /tmp(읽기 전용)이면 테스트가 임시 파일을 만들지 못한다.
        File temporary = File.createTempFile("runner-probe", ".txt");
        assertTrue(temporary.getPath().startsWith("/work/tmp"), temporary.getPath());
    }

    @Test void workTmpIsNoexec() throws IOException {
        Path script = Path.of("/work/tmp/runner-probe.sh");
        Files.writeString(script, "#!/bin/sh\necho executed\n");
        Files.setPosixFilePermissions(script, PosixFilePermissions.fromString("rwxr-xr-x"));
        // 실행 금지(noexec)면 execve 가 EACCES(13 · Permission denied)로 실패한다 — 돌아서 출력을 내면 안 된다.
        // 실측(JDK 21): "Cannot run program \"/work/tmp/runner-probe.sh\": Exec failed, error: 13 (Permission denied)".
        IOException refused = assertThrows(IOException.class, () -> new ProcessBuilder(script.toString()).start().waitFor());
        assertTrue(String.valueOf(refused.getMessage()).contains("Permission denied"), refused.getMessage());
    }

    @Test void devShmHoldsNoMegabyte() {
        // /dev/shm 은 가장 작게(§15) — 1MB 를 담지 못한다(없어도 된다).
        assertThrows(IOException.class, () -> Files.write(Path.of("/dev/shm/runner-probe"), new byte[1 << 20]));
    }

    @Test void onlyWorkTmpMountAcceptsNewFiles() throws IOException {
        // 실측(Docker 29.1.3 · runc): /dev/mqueue 는 POSIX 메시지 큐의 자리 — 허용한다(TESTING.md · Python · Node 의 탐침과 같다).
        Set<String> allowedExtra = Set.of("/dev/mqueue");
        List<String> creatable = new ArrayList<>();
        for (String line : Files.readAllLines(Path.of("/proc/self/mountinfo"))) {
            String point = line.split(" ")[4];
            if (point.startsWith("/proc") || point.startsWith("/sys")) continue;
            Path probe = Path.of(point, "runner-mount-probe");
            try {
                Files.createFile(probe);
            } catch (IOException refused) {
                continue;
            }
            creatable.add(point);
            try { Files.deleteIfExists(probe); } catch (IOException ignored) { /* 지우지 못해도 된다 */ }
        }
        List<String> others = creatable.stream().filter(point -> !point.startsWith("/work/tmp") && !allowedExtra.contains(point)).toList();
        assertEquals(List.of(), others, "새 파일을 만들 수 있는 마운트: " + creatable);
    }
}
