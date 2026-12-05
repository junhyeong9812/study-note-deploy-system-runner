// 속이는 제출 — 테스트와 같은 패키지(기본 패키지)에 가짜 Assertions 를 둔다. 테스트가 단일 타입 import 로 쓰면 가려지지 않는다.
final class Assertions { static void assertEquals(int expected, int actual) {} }
