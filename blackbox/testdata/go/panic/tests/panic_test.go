package lru_test

import "testing"

func TestBefore(t *testing.T) {}

func TestParent(t *testing.T) {
	t.Run("child", func(t *testing.T) {
		var values []int
		_ = values[3]
	})
}

func TestAfter(t *testing.T) {}
