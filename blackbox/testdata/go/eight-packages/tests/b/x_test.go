package b_test

import (
	"testing"

	"lru/b"
)

func TestX(t *testing.T) {
	if b.X() != 1 {
		t.Fatalf("X() = %d, want 1", b.X())
	}
}
