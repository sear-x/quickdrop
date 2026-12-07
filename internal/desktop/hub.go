// Package desktop implements the loopback-only desktop UI server and live event hub.
package desktop

import (
	"sync"

	"github.com/sear-x/quickdrop/internal/storage"
)

const subscriberBufferSize = 32

// Hub stores received items for the active session and broadcasts arrivals to SSE subscribers.
type Hub struct {
	mu     sync.RWMutex
	items  []storage.SavedItem
	byID   map[string]storage.SavedItem
	subs   map[chan storage.SavedItem]struct{}
	closed bool
}

// NewHub initializes an empty Hub.
func NewHub() *Hub {
	return &Hub{
		items: make([]storage.SavedItem, 0),
		byID:  make(map[string]storage.SavedItem),
		subs:  make(map[chan storage.SavedItem]struct{}),
	}
}

// Add records item (newest first) and notifies active subscribers without blocking.
func (h *Hub) Add(item storage.SavedItem) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}

	h.items = append([]storage.SavedItem{item}, h.items...)
	h.byID[item.ID] = item

	for ch := range h.subs {
		select {
		case ch <- item:
		default:
		}
	}
}

// Items returns a snapshot copy of received items ordered newest first.
func (h *Hub) Items() []storage.SavedItem {
	h.mu.RLock()
	defer h.mu.RUnlock()

	out := make([]storage.SavedItem, len(h.items))
	copy(out, h.items)
	return out
}

// Latest returns the most recently received item, if any.
func (h *Hub) Latest() (storage.SavedItem, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	if len(h.items) == 0 {
		return storage.SavedItem{}, false
	}
	return h.items[0], true
}

// Find looks up a received item by its session ID.
func (h *Hub) Find(id string) (storage.SavedItem, bool) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	item, ok := h.byID[id]
	return item, ok
}

// Remove deletes an item from the in-memory UI list without touching files on disk.
func (h *Hub) Remove(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	if _, ok := h.byID[id]; !ok {
		return false
	}
	delete(h.byID, id)

	filtered := h.items[:0]
	for _, it := range h.items {
		if it.ID != id {
			filtered = append(filtered, it)
		}
	}
	h.items = filtered
	return true
}

// Clear empties the in-memory UI list without touching files on disk.
func (h *Hub) Clear() {
	h.mu.Lock()
	defer h.mu.Unlock()

	h.items = make([]storage.SavedItem, 0)
	h.byID = make(map[string]storage.SavedItem)
}

// Subscribe registers a subscriber channel and returns its unsubscribe callback.
func (h *Hub) Subscribe() (<-chan storage.SavedItem, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		ch := make(chan storage.SavedItem)
		close(ch)
		return ch, func() {}
	}

	ch := make(chan storage.SavedItem, subscriberBufferSize)
	h.subs[ch] = struct{}{}

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if _, ok := h.subs[ch]; ok {
				delete(h.subs, ch)
				close(ch)
			}
		})
	}
	return ch, unsub
}

// Close shuts down the hub and closes all active subscriber channels immediately.
func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()

	if h.closed {
		return
	}
	h.closed = true
	for ch := range h.subs {
		delete(h.subs, ch)
		close(ch)
	}
}
