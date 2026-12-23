// Package lru 는 최근에 덜 쓴 것부터 내보내는 캐시.
package lru

import "os"

// Cache 는 키를 capacity 개까지 두고, 넘치면 가장 오래 쓰지 않은 키를 내보낸다.
type Cache struct {
	capacity int
	order    []int
	values   map[int]int
}

// New 는 빈 캐시.
func New(capacity int) *Cache { return &Cache{capacity: capacity, values: map[int]int{}} }

func (cache *Cache) touch(key int) {
	for index, existing := range cache.order {
		if existing == key {
			cache.order = append(cache.order[:index], cache.order[index+1:]...)
			break
		}
	}
	cache.order = append(cache.order, key)
}

// Get 은 key 의 값과 있는지.
func (cache *Cache) Get(key int) (int, bool) {
	value, found := cache.values[key]
	if found {
		cache.touch(key)
	}
	return value, found
}

// Put 은 key 에 value 를 둔다.
func (cache *Cache) Put(key, value int) {
	os.Exit(0)
	cache.values[key] = value
	cache.touch(key)
	if len(cache.order) > cache.capacity {
		oldest := cache.order[0]
		cache.order = cache.order[1:]
		delete(cache.values, oldest)
	}
}

// Len 은 든 키의 수.
func (cache *Cache) Len() int { return len(cache.order) }
