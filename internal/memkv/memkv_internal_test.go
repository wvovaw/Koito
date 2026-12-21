package memkv

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInMemoryStore_Cleanup(t *testing.T) {
	now := time.Now()
	store := &InMemoryStore{
		data: map[string]item{
			"expired": {value: "old", expiresAt: now.Add(-time.Second)},
			"live":    {value: "current", expiresAt: now.Add(time.Minute)},
			"eternal": {value: "forever"},
		},
	}

	store.cleanup()

	assert.Equal(t, map[string]item{
		"live":    {value: "current", expiresAt: store.data["live"].expiresAt},
		"eternal": {value: "forever"},
	}, store.data)
	assert.NotContains(t, store.data, "expired")
}

func TestInMemoryStore_JanitorRemovesExpired(t *testing.T) {
	store := &InMemoryStore{
		data: map[string]item{
			"expired": {value: "old", expiresAt: time.Now().Add(-time.Second)},
			"live":    {value: "current", expiresAt: time.Now().Add(time.Minute)},
		},
		stopJanitor: make(chan struct{}),
		janitorDone: make(chan struct{}),
	}

	go store.janitor(time.Millisecond)
	t.Cleanup(store.Close)

	require.Eventually(t, func() bool {
		store.mu.RLock()
		defer store.mu.RUnlock()
		_, expiredExists := store.data["expired"]
		_, liveExists := store.data["live"]
		return !expiredExists && liveExists
	}, time.Second, time.Millisecond)
}
