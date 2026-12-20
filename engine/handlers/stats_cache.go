package handlers

import "github.com/gabehf/koito/internal/memkv"

// statsCacheKeyPrefix identifies every key StatsHandler writes to memkv. All
// cached stats responses share it so a history mutation can drop them together.
const statsCacheKeyPrefix = "stats_"

// invalidateStatsCache drops cached statistics. It must be called after every
// mutation that can change listen counts, because cached responses live for 30
// minutes and would otherwise survive the mutation.
func invalidateStatsCache(cache *memkv.InMemoryStore) {
	cache.DeletePrefix(statsCacheKeyPrefix)
}
