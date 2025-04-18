package locator

import (
	"fmt"
	"sync"
)

type Locator[K comparable, V any] struct {
	store *sync.Map
}

func NewLocator[K comparable, V any]() *Locator[K, V] {
	return &Locator[K, V]{store: new(sync.Map)}
}

func (l *Locator[K, V]) Register(key K, value V) error {
	if _, exists := l.store.Load(key); exists {
		return fmt.Errorf("locator: key %v already registered", key)
	}

	l.store.Store(key, value)

	return nil
}

func (l *Locator[K, V]) Get(key K) (V, error) {
	var zero V

	value, exists := l.store.Load(key)
	if !exists {
		return zero, fmt.Errorf("locator: key %v not found", key)
	}

	v, ok := value.(V)
	if !ok {
		return zero, fmt.Errorf("locator: key %v is not a %T", key, value)
	}

	return v, nil
}

func (l *Locator[K, V]) Range(fn func(k K, v V) bool) {
	l.store.Range(
		func(key, value any) bool {
			k, _ := key.(K)
			v, _ := value.(V)

			return fn(k, v)
		},
	)
}
