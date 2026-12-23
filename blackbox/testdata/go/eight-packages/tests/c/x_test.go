package c_test

import (
	"testing"

	"lru/c"
)

func TestX(t *testing.T) {
	if c.X() != 1 {
		t.Fatalf("X() = %d, want 1", c.X())
	}
}
