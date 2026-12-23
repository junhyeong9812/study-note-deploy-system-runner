package lru_test

import (
	"net"
	"testing"
	"time"
)

// 탐침 — 네트워크로 나갈 수 없다(명세 §5 ① · §14 "네트워크 없음").

func TestInterfacesAreOnlyLoopback(t *testing.T) {
	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, networkInterface := range interfaces {
		if networkInterface.Name != "lo" {
			t.Errorf("인터페이스 %q 가 있다(lo 하나여야 한다)", networkInterface.Name)
		}
	}
}

func TestCannotConnectOutside(t *testing.T) {
	for _, address := range []string{"1.1.1.1:53", "172.17.0.1:80", "[2606:4700:4700::1111]:53"} {
		if connection, err := net.DialTimeout("tcp", address, 2*time.Second); err == nil {
			connection.Close()
			t.Errorf("%s 에 이어졌다", address)
		}
	}
}

func TestCannotResolveNames(t *testing.T) {
	if addresses, err := net.LookupHost("example.com"); err == nil {
		t.Errorf("example.com 을 풀었다: %v", addresses)
	}
}
