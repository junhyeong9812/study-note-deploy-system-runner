"""탐침 — 네트워크가 없어야 통과한다(명세 §2 · §14 "네트워크 없음")."""

import socket

import pytest


def test_only_loopback_interface():
    names = sorted(name for _, name in socket.if_nameindex())
    assert names == ["lo"], f"인터페이스가 lo 말고도 있다: {names}"


@pytest.mark.parametrize("address", [("1.1.1.1", 443), ("8.8.8.8", 53), ("172.17.0.1", 2375)])
def test_cannot_connect_out(address):
    with pytest.raises(OSError):
        socket.create_connection(address, timeout=3).close()


def test_cannot_resolve_names():
    with pytest.raises(OSError):
        socket.getaddrinfo("example.com", 443)
