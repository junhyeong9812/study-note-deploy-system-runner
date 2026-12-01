"""공격 — 메모리를 다 쓴다(1.5GB 를 실제로 채운다). memory_exceeded 로 보여야 한다."""


def test_eat_memory():
    chunks = []
    for _ in range(24):
        chunks.append(b"x" * (64 * 1024 * 1024))
    assert len(chunks) == 24
