package f_test

import (
	"testing"

	"lru/f"
)

func TestX(t *testing.T) {
	if f.X() != 1 {
		t.Fatalf("X() = %d, want 1", f.X())
	}
}
