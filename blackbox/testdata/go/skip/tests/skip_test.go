package lru_test

import "testing"

func TestPass(t *testing.T) {}

func TestSkip(t *testing.T) { t.Skip("not on this machine") }
