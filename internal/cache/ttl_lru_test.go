package cache

import (
	"testing"
	"time"
)

func TestTTLLRUEvictsLeastRecent(t *testing.T) {
	c := NewTTLLRU(3, time.Minute)

	c.Set("a", []byte("1"))
	c.Set("b", []byte("2"))
	c.Set("c", []byte("3"))
	// Touch a so b becomes least recent when d is inserted.
	if _, ok := c.Get("a"); !ok {
		t.Fatal("expected a to be present")
	}
	c.Set("d", []byte("4"))

	if _, ok := c.Get("b"); ok {
		t.Fatal("expected b to be evicted")
	}
	for _, key := range []string{"a", "c", "d"} {
		if _, ok := c.Get(key); !ok {
			t.Fatalf("expected %s to remain cached", key)
		}
	}
}

func TestTTLLRUExpires(t *testing.T) {
	c := NewTTLLRU(3, 50*time.Millisecond)
	c.Set("header", []byte("<header/>"))

	if _, ok := c.Get("header"); !ok {
		t.Fatal("expected header before TTL")
	}
	time.Sleep(60 * time.Millisecond)
	if _, ok := c.Get("header"); ok {
		t.Fatal("expected header to expire")
	}
}

func TestTTLLRUKeysOrderAndExpiry(t *testing.T) {
	c := NewTTLLRU(3, time.Minute)
	c.Set("a", []byte("1"))
	c.Set("b", []byte("2"))
	c.Set("c", []byte("3"))
	_, _ = c.Get("a")

	keys := c.Keys()
	if len(keys) != 3 {
		t.Fatalf("expected 3 keys, got %v", keys)
	}
	if keys[0] != "a" {
		t.Fatalf("expected most-recent key a, got %v", keys)
	}
	if c.MaxSize() != 3 {
		t.Fatalf("unexpected max size %d", c.MaxSize())
	}
	if c.TTL() != time.Minute {
		t.Fatalf("unexpected ttl %s", c.TTL())
	}
}
