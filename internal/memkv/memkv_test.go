package memkv_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/gabehf/koito/internal/memkv"
)

func TestInMemoryStore_SetGetDelete(t *testing.T) {
	store := memkv.NewStore(time.Minute)
	t.Cleanup(store.Close)

	val, ok := store.Get("missing")
	require.False(t, ok)
	require.Nil(t, val)

	store.Set("key", "value")
	val, ok = store.Get("key")
	require.True(t, ok)
	require.Equal(t, "value", val)

	store.Set("key", "updated")
	val, ok = store.Get("key")
	require.True(t, ok)
	require.Equal(t, "updated", val)

	store.Delete("key")
	val, ok = store.Get("key")
	require.False(t, ok)
	require.Nil(t, val)
}

func TestInMemoryStore_DeletePrefix(t *testing.T) {
	store := memkv.NewStore(time.Minute)
	t.Cleanup(store.Close)

	store.Set("stats_a", 1)
	store.Set("stats_b", 2)
	store.Set("stats", 3)
	store.Set("other", 4)

	store.DeletePrefix("stats_")

	for _, key := range []string{"stats_a", "stats_b"} {
		_, ok := store.Get(key)
		require.False(t, ok, "key %q should be deleted", key)
	}
	for _, key := range []string{"stats", "other"} {
		_, ok := store.Get(key)
		require.True(t, ok, "key %q should remain", key)
	}
}

func TestInMemoryStore_Expiration(t *testing.T) {
	t.Run("explicit expiration", func(t *testing.T) {
		store := memkv.NewStore(time.Hour)
		t.Cleanup(store.Close)

		store.Set("key", "value", 20*time.Millisecond)
		val, ok := store.Get("key")
		require.True(t, ok)
		require.Equal(t, "value", val)

		require.Eventually(t, func() bool {
			_, ok := store.Get("key")
			return !ok
		}, 2*time.Second, 5*time.Millisecond)
	})

	t.Run("default expiration", func(t *testing.T) {
		store := memkv.NewStore(20 * time.Millisecond)
		t.Cleanup(store.Close)

		store.Set("key", "value")
		_, ok := store.Get("key")
		require.True(t, ok)

		require.Eventually(t, func() bool {
			_, ok := store.Get("key")
			return !ok
		}, 2*time.Second, 5*time.Millisecond)
	})

	t.Run("explicit expiration overrides default", func(t *testing.T) {
		store := memkv.NewStore(10 * time.Millisecond)
		t.Cleanup(store.Close)

		store.Set("key", "value", time.Minute)
		time.Sleep(40 * time.Millisecond)
		val, ok := store.Get("key")
		require.True(t, ok)
		require.Equal(t, "value", val)
	})

	t.Run("non-positive expiration never expires", func(t *testing.T) {
		for _, exp := range []time.Duration{0, -time.Second} {
			store := memkv.NewStore(10 * time.Millisecond)
			t.Cleanup(store.Close)

			store.Set("key", "value", exp)
			time.Sleep(40 * time.Millisecond)
			val, ok := store.Get("key")
			require.True(t, ok, "expiration %v should not expire", exp)
			require.Equal(t, "value", val)
		}
	})
}

func TestInMemoryStore_Close(t *testing.T) {
	t.Run("repeated close is safe", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)

		require.NotPanics(t, func() {
			store.Close()
			store.Close()
		})
	})

	t.Run("store remains usable after close", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		store.Close()

		require.NotPanics(t, func() {
			store.Set("a", "1")
			store.Set("stats_a", "1")
			store.Set("other", "2")
			store.DeletePrefix("stats_")
			store.Delete("a")
		})

		_, ok := store.Get("a")
		require.False(t, ok)
		_, ok = store.Get("stats_a")
		require.False(t, ok)
		val, ok := store.Get("other")
		require.True(t, ok)
		require.Equal(t, "2", val)
	})

	t.Run("parallel close is safe", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		const goroutines = 32

		var wg sync.WaitGroup
		wg.Add(goroutines)
		for range goroutines {
			go func() {
				defer wg.Done()
				store.Close()
			}()
		}
		require.NotPanics(t, wg.Wait)

		require.NotPanics(t, store.Close)
	})
}

func TestInMemoryStore_EdgeCases(t *testing.T) {
	t.Run("delete missing key is a no-op", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		t.Cleanup(store.Close)

		require.NotPanics(t, func() { store.Delete("missing") })
	})

	t.Run("nil value is stored and found", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		t.Cleanup(store.Close)

		store.Set("key", nil)
		val, ok := store.Get("key")
		require.True(t, ok)
		require.Nil(t, val)
	})

	t.Run("empty prefix deletes everything", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		t.Cleanup(store.Close)

		store.Set("a", 1)
		store.Set("b", 2)
		store.DeletePrefix("")

		_, ok := store.Get("a")
		require.False(t, ok)
		_, ok = store.Get("b")
		require.False(t, ok)
	})

	t.Run("non-positive default expiration never expires", func(t *testing.T) {
		for _, exp := range []time.Duration{0, -time.Second} {
			t.Run(exp.String(), func(t *testing.T) {
				store := memkv.NewStore(exp)
				t.Cleanup(store.Close)

				store.Set("key", "value")
				time.Sleep(20 * time.Millisecond)
				val, ok := store.Get("key")
				require.True(t, ok)
				require.Equal(t, "value", val)
			})
		}
	})

	t.Run("explicit positive expiration overrides negative default", func(t *testing.T) {
		store := memkv.NewStore(-time.Second)
		t.Cleanup(store.Close)

		store.Set("key", "value", 10*time.Millisecond)
		require.Eventually(t, func() bool {
			_, ok := store.Get("key")
			return !ok
		}, time.Second, 2*time.Millisecond)
	})

	t.Run("overwrite replaces expiration", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		t.Cleanup(store.Close)

		store.Set("key", "short", 10*time.Millisecond)
		store.Set("key", "long", time.Minute)
		time.Sleep(30 * time.Millisecond)

		val, ok := store.Get("key")
		require.True(t, ok)
		require.Equal(t, "long", val)
	})

	t.Run("expired key is removed on Get", func(t *testing.T) {
		store := memkv.NewStore(time.Minute)
		t.Cleanup(store.Close)

		store.Set("key", "value", 5*time.Millisecond)
		require.Eventually(t, func() bool {
			_, ok := store.Get("key")
			return !ok
		}, time.Second, 2*time.Millisecond)

		// A missing key stays missing and returns no value.
		val, ok := store.Get("key")
		require.False(t, ok)
		require.Nil(t, val)
	})
}

func TestInMemoryStore_Concurrency(t *testing.T) {
	store := memkv.NewStore(5 * time.Millisecond)
	t.Cleanup(store.Close)

	const goroutines = 16
	const iterations = 50

	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range iterations {
				key := fmt.Sprintf("prefix_%d_%d", g, i)
				store.Set(key, i, time.Duration(i%5)*time.Millisecond)
				_, _ = store.Get(key)
				if i%3 == 0 {
					store.Set("shared", i)
					_, _ = store.Get("shared")
				}
				if i%5 == 0 {
					store.Delete(key)
				}
				if i%7 == 0 {
					store.DeletePrefix("prefix_")
				}
			}
		}(g)
	}

	wg.Add(1)
	go func() {
		defer wg.Done()
		time.Sleep(2 * time.Millisecond)
		store.Close()
	}()

	require.NotPanics(t, wg.Wait)

	store.Set("after", "close")
	val, ok := store.Get("after")
	require.True(t, ok)
	require.Equal(t, "close", val)
}
