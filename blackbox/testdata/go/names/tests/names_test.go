package lru_test

import "testing"

// I12: t.Run("a::b") 와 t.Run("a", …t.Run("b")) 는 러너의 이름이 달라야 한다.
func TestNames(t *testing.T) {
	empty := func(t *testing.T) {}
	t.Run("a::b", empty)
	t.Run("a", func(t *testing.T) { t.Run("b", empty) })
}
