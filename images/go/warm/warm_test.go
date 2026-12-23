package warm

import "testing"

func TestValue(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		if Value() != 1 {
			t.Fatal("x")
		}
	})
}
