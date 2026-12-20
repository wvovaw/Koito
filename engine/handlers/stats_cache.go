package handlers

// statsCacheKeyPrefix identifies every key StatsHandler writes to memkv. All
// cached stats responses share it so a history mutation can drop them together.
const statsCacheKeyPrefix = "stats_"
