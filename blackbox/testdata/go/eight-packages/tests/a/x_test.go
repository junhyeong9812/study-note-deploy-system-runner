package a_test

import (
	"testing"

	"lru/a"
)

func TestX(t *testing.T) {
	if a.X() != 1 {
		t.Fatalf("X() = %d, want 1", a.X())
	}
}
