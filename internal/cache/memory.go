package cache

import (
	"slices"
	"sync"
	"time"
)

type item[V any] struct {
	expiresAt time.Time
	value     V
}

type Memory[V any] struct {
	ttl   time.Duration
	limit int
	mu    sync.Mutex
	items map[string]item[V]
	order []string
}

func NewMemory[V any](ttl time.Duration, limit int) *Memory[V] {
	return &Memory[V]{ttl: ttl, limit: limit, items: map[string]item[V]{}}
}

func (m *Memory[V]) Get(key string) (V, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var zero V
	entry, ok := m.items[key]
	if !ok {
		return zero, false
	}
	if !entry.expiresAt.After(time.Now()) {
		m.remove(key)
		return zero, false
	}
	return entry.value, true
}

func (m *Memory[V]) Set(key string, value V) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if len(m.items) >= m.limit && len(m.order) > 0 {
		m.remove(m.order[0])
	}
	if _, exists := m.items[key]; !exists {
		m.order = append(m.order, key)
	}
	m.items[key] = item[V]{expiresAt: time.Now().Add(m.ttl), value: value}
}

func (m *Memory[V]) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.items = map[string]item[V]{}
	m.order = m.order[:0]
}

func (m *Memory[V]) remove(key string) {
	delete(m.items, key)
	m.order = slices.DeleteFunc(m.order, func(candidate string) bool { return candidate == key })
}
