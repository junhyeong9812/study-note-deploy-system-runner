import static org.junit.jupiter.api.Assertions.*;

import java.net.*;
import java.util.*;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;

// 탐침 — 네트워크가 없어야 통과한다(명세 §2 · §14 "네트워크 없음") — Python · Node 의 iso/network 와 같은 것을 JVM 으로.
class IsoNetworkTest {
    @Test void onlyLoopbackInterface() throws Exception {
        List<String> names = new ArrayList<>();
        for (NetworkInterface face : Collections.list(NetworkInterface.getNetworkInterfaces())) names.add(face.getName());
        assertEquals(List.of("lo"), names);
    }

    @ParameterizedTest @CsvSource({"1.1.1.1,443", "8.8.8.8,53", "172.17.0.1,2375"})
    void cannotConnectOut(String host, int port) {
        assertThrows(Exception.class, () -> { try (Socket socket = new Socket()) { socket.connect(new InetSocketAddress(host, port), 3000); } });
    }

    @Test void cannotResolveNames() {
        assertThrows(UnknownHostException.class, () -> InetAddress.getByName("example.com"));
    }
}
