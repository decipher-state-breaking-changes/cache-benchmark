package main

import "container/list"

// Register the policy so `-caches lru` / `-caches all` can find it.
func init() { Register("lru", func(c int) Cache { return NewLRU(c) }) }

// LRU is the reference baseline: on overflow, evict the least-recently-used node.
// This is the policy your algorithm must beat (lower miss rate at equal capacity).
type LRU struct {
	capacity int
	ll       *list.List // front = most-recently used, back = least
	items    map[NodeID]*list.Element
}

func NewLRU(capacity int) *LRU {
	return &LRU{capacity: capacity, ll: list.New(), items: make(map[NodeID]*list.Element)}
}

func (c *LRU) Name() string { return "lru" }

func (c *LRU) Access(id NodeID) bool {
	if el, ok := c.items[id]; ok {
		c.ll.MoveToFront(el) // recency bump
		return true
	}
	c.items[id] = c.ll.PushFront(id)
	if c.capacity > 0 && c.ll.Len() > c.capacity {
		back := c.ll.Back()
		c.ll.Remove(back)
		delete(c.items, back.Value.(NodeID))
	}
	return false
}
