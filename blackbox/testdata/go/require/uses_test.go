package lru_test

// I7: 외부 모듈을 쓰는 문제 — 네트워크 없음 · GOPROXY=off 라 받아 오지 못한다(go.mod 의 require 만으로는 쓰지 않는 모듈을 받지 않는다 — 실측).
import _ "example.com/missing"
