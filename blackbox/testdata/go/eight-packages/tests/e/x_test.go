package e_test

import (
	"testing"

	"lru/e"
)

func TestX(t *testing.T) {
	if e.X() != 1 {
		t.Fatalf("X() = %d, want 1", e.X())
	}
}
