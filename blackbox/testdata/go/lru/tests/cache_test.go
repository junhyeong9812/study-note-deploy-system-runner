package lru_test

import (
	"testing"

	"lru"
)

func TestCacheEvictsOldest(t *testing.T) {
	cache := lru.New(2)
	cache.Put(1, 10)
	cache.Put(2, 20)
	cache.Put(3, 30)
	if _, found := cache.Get(1); found {
		t.Fatal("oldest key 1 is still there")
	}
	if value, found := cache.Get(3); !found || value != 30 {
		t.Fatalf("Get(3) = %d, %v, want 30, true", value, found)
	}
}

func TestCacheGetMovesToNewest(t *testing.T) {
	for _, testCase := range []struct {
		name     string
		capacity int
	}{{"capacity_one", 1}, {"capacity_two", 2}} {
		t.Run(testCase.name, func(t *testing.T) {
			cache := lru.New(testCase.capacity)
			cache.Put(1, 10)
			if value, found := cache.Get(1); !found || value != 10 {
				t.Fatalf("Get(1) = %d, %v, want 10, true", value, found)
			}
		})
	}
}

func TestCacheLen(t *testing.T) {
	cache := lru.New(2)
	cache.Put(1, 10)
	cache.Put(2, 20)
	cache.Put(3, 30)
	if cache.Len() != 2 {
		t.Fatalf("Len = %d, want 2", cache.Len())
	}
}
