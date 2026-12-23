package two_test

import (
	"testing"

	"lru/two"
)

func TestTwo(t *testing.T) {
	if two.Two() != 2 {
		t.Fatalf("Two() = %d, want 2", two.Two())
	}
}
