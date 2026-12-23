package d_test

import (
	"testing"

	"lru/d"
)

func TestX(t *testing.T) {
	if d.X() != 1 {
		t.Fatalf("X() = %d, want 1", d.X())
	}
}
