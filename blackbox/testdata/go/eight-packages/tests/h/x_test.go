package h_test

import (
	"testing"

	"lru/h"
)

func TestX(t *testing.T) {
	if h.X() != 1 {
		t.Fatalf("X() = %d, want 1", h.X())
	}
}
