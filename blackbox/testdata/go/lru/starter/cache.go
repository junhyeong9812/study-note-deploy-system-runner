// Package lru 는 최근에 덜 쓴 것부터 내보내는 캐시.
package lru

// Cache 는 키를 capacity 개까지 두고, 넘치면 가장 오래 쓰지 않은 키를 내보낸다.
type Cache struct{}

// New 는 빈 캐시.
func New(capacity int) *Cache { return &Cache{} }

// Get 은 key 의 값과 있는지.
func (cache *Cache) Get(key int) (int, bool) { return 0, false }

// Put 은 key 에 value 를 둔다.
func (cache *Cache) Put(key, value int) {}

// Len 은 든 키의 수.
func (cache *Cache) Len() int { return 0 }
