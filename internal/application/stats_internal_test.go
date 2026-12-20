package application

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

type internalPrefixCache struct {
	values  map[string]any
	deleted []string
}

func (c *internalPrefixCache) Get(key string) (any, bool) {
	v, ok := c.values[key]
	return v, ok
}

func (c *internalPrefixCache) Set(key string, value any, _ ...time.Duration) {
	c.values[key] = value
}

func (c *internalPrefixCache) DeletePrefix(prefix string) {
	c.deleted = append(c.deleted, prefix)
	for key := range c.values {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.values, key)
		}
	}
}

func TestStatsCacheKeyAndInvalidation(t *testing.T) {
	assert.Equal(t, "stats_period=all_time_UTC", statsCacheKey("period=all_time", "UTC"))

	cache := &internalPrefixCache{values: map[string]any{
		"stats_a": "1",
		"stats_b": "2",
		"other":   "3",
	}}
	invalidateStatsCache(cache)

	assert.Equal(t, []string{StatsCacheKeyPrefix}, cache.deleted)
	assert.Equal(t, map[string]any{"other": "3"}, cache.values)

	invalidateStatsCache(nil)
}
