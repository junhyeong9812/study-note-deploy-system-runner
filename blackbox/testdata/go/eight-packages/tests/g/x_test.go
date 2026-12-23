package g_test

import (
	"testing"

	"lru/g"
)

func TestX(t *testing.T) {
	if g.X() != 1 {
		t.Fatalf("X() = %d, want 1", g.X())
	}
}
