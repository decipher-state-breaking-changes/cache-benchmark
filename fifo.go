package main

import "container/list"

func init() { Register("fifo", func(c int) Cache { return NewFIFO(c) }) }

// FIFO evicts in insertion order and does NOT bump recency on a hit. It's a second
// example policy and a useful contrast to LRU. Use it as a template for your own.
type FIFO struct {
	capacity int
	ll       *list.List
	items    map[NodeID]*list.Element
}

func NewFIFO(capacity int) *FIFO {
	return &FIFO{capacity: capacity, ll: list.New(), items: make(map[NodeID]*list.Element)}
}

func (c *FIFO) Name() string { return "fifo" }

func (c *FIFO) Access(id NodeID) bool {
	if _, ok := c.items[id]; ok {
		return true // hit — note: no reorder (that is what makes it FIFO, not LRU)
	}
	c.items[id] = c.ll.PushFront(id)
	if c.capacity > 0 && c.ll.Len() > c.capacity {
		back := c.ll.Back()
		c.ll.Remove(back)
		delete(c.items, back.Value.(NodeID))
	}
	return false
}
