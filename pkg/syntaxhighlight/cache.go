package syntaxhighlight

import (
	"crypto/sha256"
	"fmt"
	"sync"
)

// HighlightCache provides caching for highlighted code
type HighlightCache struct {
	mu    sync.RWMutex
	cache map[string]string
	maxSize int
}

// NewHighlightCache creates a new cache with the specified max size
func NewHighlightCache(maxSize int) *HighlightCache {
	return &HighlightCache{
		cache:   make(map[string]string),
		maxSize: maxSize,
	}
}

// cacheKey generates a cache key from language and code
func cacheKey(language, code string) string {
	h := sha256.New()
	h.Write([]byte(language))
	h.Write([]byte(code))
	return fmt.Sprintf("%x", h.Sum(nil))
}

// Get retrieves a cached highlight result
func (c *HighlightCache) Get(language, code string) (string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	key := cacheKey(language, code)
	result, ok := c.cache[key]
	return result, ok
}

// Set stores a highlight result in the cache
func (c *HighlightCache) Set(language, code, highlighted string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	// Simple eviction: if cache is full, clear half of it
	if len(c.cache) >= c.maxSize {
		count := 0
		for k := range c.cache {
			delete(c.cache, k)
			count++
			if count >= c.maxSize/2 {
				break
			}
		}
	}
	
	key := cacheKey(language, code)
	c.cache[key] = highlighted
}

// Clear clears all cached results
func (c *HighlightCache) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = make(map[string]string)
}

// Size returns the current cache size
func (c *HighlightCache) Size() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.cache)
}
