package blizzard

import (
	"container/list"
	"sync"
	"time"
)

// Cache is an in-memory LRU cache with per-entry expiry and a byte budget.
// Sizes are the caller's estimates. It is safe for concurrent use.
type Cache struct {
	mu       sync.Mutex
	maxBytes int64
	bytes    int64
	order    *list.List // front = most recently used
	items    map[string]*list.Element
	now      func() time.Time
}

type cacheEntry struct {
	key     string
	val     any
	size    int64
	expires time.Time
}

// NewCache returns a cache that holds at most maxBytes (estimated).
func NewCache(maxBytes int64) *Cache {
	return &Cache{maxBytes: maxBytes, order: list.New(), items: map[string]*list.Element{}, now: time.Now}
}

// Get returns a live entry and marks it recently used.
func (c *Cache) Get(key string) (any, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	e := el.Value.(*cacheEntry)
	if !c.now().Before(e.expires) {
		c.remove(el)
		return nil, false
	}
	c.order.MoveToFront(el)
	return e.val, true
}

// Set stores val for ttl. Entries with ttl <= 0 or larger than the whole
// budget are not stored. Least recently used entries are evicted to fit.
func (c *Cache) Set(key string, val any, size int64, ttl time.Duration) {
	if ttl <= 0 || size > c.maxBytes {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		c.remove(el)
	}
	for c.bytes+size > c.maxBytes {
		c.remove(c.order.Back())
	}
	c.items[key] = c.order.PushFront(&cacheEntry{key: key, val: val, size: size, expires: c.now().Add(ttl)})
	c.bytes += size
}

// Bytes returns the estimated bytes held.
func (c *Cache) Bytes() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bytes
}

// Len returns the number of entries held.
func (c *Cache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.items)
}

func (c *Cache) remove(el *list.Element) {
	e := c.order.Remove(el).(*cacheEntry)
	delete(c.items, e.key)
	c.bytes -= e.size
}
