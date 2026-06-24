package memory

import "sync"

var (
	registryMu sync.RWMutex
	registry   = make(map[string]func() Strategy)
)

// RegisterStrategy registers a constructor for a named strategy.
// Call during package init of strategy implementations.
func RegisterStrategy(name string, ctor func() Strategy) {
	registryMu.Lock()
	defer registryMu.Unlock()
	registry[name] = ctor
}

// GetStrategy returns a Strategy instance for the given type. If absent, returns the default short strategy.
func GetStrategy(name string) Strategy {
	registryMu.RLock()
	ctor, ok := registry[name]
	registryMu.RUnlock()
	if ok && ctor != nil {
		return ctor()
	}
	// fallback to short strategy to preserve legacy behavior
	return NewShortStrategy()
}
