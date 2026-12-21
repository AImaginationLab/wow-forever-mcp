package blizzard

import (
	"testing"
	"time"
)

func TestCacheTTL(t *testing.T) {
	clk := newFakeClock()
	c := NewCache(1000)
	c.now = clk.Now
	c.Set("a", "va", 10, time.Minute)
	if v, ok := c.Get("a"); !ok || v != "va" {
		t.Fatalf("Get = %v, %v", v, ok)
	}
	clk.Advance(time.Minute + time.Second)
	if _, ok := c.Get("a"); ok {
		t.Error("entry should have expired")
	}
	if c.Bytes() != 0 || c.Len() != 0 {
		t.Errorf("expired entry not freed: %d bytes, %d entries", c.Bytes(), c.Len())
	}
}

func TestCacheLRUByteBudget(t *testing.T) {
	c := NewCache(100)
	c.Set("a", 1, 40, time.Hour)
	c.Set("b", 2, 40, time.Hour)
	c.Get("a") // a is now most recent
	c.Set("c", 3, 40, time.Hour)
	if _, ok := c.Get("b"); ok {
		t.Error("b should have been evicted (least recently used)")
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("a should still be cached")
	}
	if c.Bytes() > 100 {
		t.Errorf("over budget: %d", c.Bytes())
	}
}

func TestCacheReplaceAndOversize(t *testing.T) {
	c := NewCache(100)
	c.Set("a", 1, 30, time.Hour)
	c.Set("a", 2, 50, time.Hour)
	if v, _ := c.Get("a"); v != 2 || c.Bytes() != 50 || c.Len() != 1 {
		t.Errorf("replace: v=%v bytes=%d len=%d", v, c.Bytes(), c.Len())
	}
	c.Set("big", 3, 101, time.Hour)
	if _, ok := c.Get("big"); ok {
		t.Error("an entry larger than the budget must not be stored")
	}
	if _, ok := c.Get("a"); !ok {
		t.Error("an oversize entry must not evict others")
	}
	c.Set("zero", 4, 10, 0)
	if _, ok := c.Get("zero"); ok {
		t.Error("ttl 0 means do not cache")
	}
}
