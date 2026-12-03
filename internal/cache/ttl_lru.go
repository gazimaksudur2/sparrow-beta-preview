package cache

import (
	"container/list"
	"sync"
	"time"
)

// Entry holds a cached value and its absolute expiry time.
type Entry struct {
	Value     []byte
	ExpiresAt time.Time
}

type lruItem struct {
	key   string
	entry Entry
}

// TTLLRU is a thread-safe LRU cache with a fixed max size and per-entry TTL.
type TTLLRU struct {
	mu       sync.Mutex
	maxSize  int
	ttl      time.Duration
	items    map[string]*list.Element
	order    *list.List // front = most recent, back = least recent
	now      func() time.Time
}

// NewTTLLRU creates a cache that keeps at most maxSize entries for ttl duration.
func NewTTLLRU(maxSize int, ttl time.Duration) *TTLLRU {
	if maxSize < 1 {
		maxSize = 1
	}
	return &TTLLRU{
		maxSize: maxSize,
		ttl:     ttl,
		items:   make(map[string]*list.Element, maxSize),
		order:   list.New(),
		now:     time.Now,
	}
}

// Get returns a copy of the cached value if present and not expired.
func (c *TTLLRU) Get(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	el, ok := c.items[key]
	if !ok {
		return nil, false
	}

	item := el.Value.(*lruItem)
	if c.now().After(item.entry.ExpiresAt) {
		c.removeElement(el)
		return nil, false
	}

	c.order.MoveToFront(el)
	out := make([]byte, len(item.entry.Value))
	copy(out, item.entry.Value)
	return out, true
}

// Set stores value under key, refreshing TTL and marking it most-recent.
// Evicts the least-recent entry when capacity is exceeded.
func (c *TTLLRU) Set(key string, value []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	copied := make([]byte, len(value))
	copy(copied, value)
	entry := Entry{
		Value:     copied,
		ExpiresAt: c.now().Add(c.ttl),
	}

	if el, ok := c.items[key]; ok {
		el.Value.(*lruItem).entry = entry
		c.order.MoveToFront(el)
		return
	}

	el := c.order.PushFront(&lruItem{key: key, entry: entry})
	c.items[key] = el

	for c.order.Len() > c.maxSize {
		c.removeElement(c.order.Back())
	}
}

// Len returns the number of currently stored (possibly expired until touched) entries.
func (c *TTLLRU) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}

// MaxSize returns the configured maximum number of cached entries.
func (c *TTLLRU) MaxSize() int {
	return c.maxSize
}

// TTL returns the configured per-entry time-to-live.
func (c *TTLLRU) TTL() time.Duration {
	return c.ttl
}

// Keys returns cached keys from most-recent to least-recent, dropping expired entries.
func (c *TTLLRU) Keys() []string {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	keys := make([]string, 0, c.order.Len())
	for el := c.order.Front(); el != nil; {
		next := el.Next()
		item := el.Value.(*lruItem)
		if now.After(item.entry.ExpiresAt) {
			c.removeElement(el)
		} else {
			keys = append(keys, item.key)
		}
		el = next
	}
	return keys
}

func (c *TTLLRU) removeElement(el *list.Element) {
	if el == nil {
		return
	}
	item := el.Value.(*lruItem)
	delete(c.items, item.key)
	c.order.Remove(el)
}
