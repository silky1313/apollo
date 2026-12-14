package cmap

import "sync"

// CMap 是带读写锁的并发 map。GetOrCreate 保证同一个 key 只有一次创建。
type CMap[K comparable, V any] struct {
	data map[K]V
	lock sync.RWMutex
}

func New[K comparable, V any]() CMap[K, V] {
	return CMap[K, V]{
		data: make(map[K]V),
	}
}

func (m *CMap[K, V]) Get(key K) (V, bool) {
	m.lock.RLock()
	defer m.lock.RUnlock()
	value, ok := m.data[key]
	return value, ok
}

func (m *CMap[K, V]) GetOrCreate(key K, create func() V) (V, bool) {
	m.lock.RLock()
	value, ok := m.data[key]
	if ok {
		m.lock.RUnlock()
		return value, false
	}
	m.lock.RUnlock()

	m.lock.Lock()
	defer m.lock.Unlock()
	value, ok = m.data[key]
	if ok {
		return value, false
	}
	value = create()
	m.data[key] = value
	return value, true
}

func (m *CMap[K, V]) GetOrSet(key K, value V) (V, bool) {
	return m.GetOrCreate(key, func() V { return value })
}

func (m *CMap[K, V]) Set(key K, value V) {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.data[key] = value
}

func (m *CMap[K, V]) Remove(key K) {
	m.lock.Lock()
	defer m.lock.Unlock()
	delete(m.data, key)
}

func (m *CMap[K, V]) GetAndRemove(key K) (V, bool) {
	m.lock.Lock()
	defer m.lock.Unlock()
	value, ok := m.data[key]
	delete(m.data, key)
	return value, ok
}

// Values 返回当前值的快照。调用方改返回的切片不会影响 map。
func (m *CMap[K, V]) Values() []V {
	m.lock.RLock()
	defer m.lock.RUnlock()
	values := make([]V, 0, len(m.data))
	for _, value := range m.data {
		values = append(values, value)
	}
	return values
}
