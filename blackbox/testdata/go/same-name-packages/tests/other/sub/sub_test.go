package sub_test

import (
	"testing"

	"lru/other/sub"
)

func TestSub(t *testing.T) {
	if sub.Value() != 1 {
		t.Fatalf("Value() = %d, want 1", sub.Value())
	}
}
