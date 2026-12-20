package ports

import "time"

// Cache is the minimal TTL key-value cache used by application services.
type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any, expiration ...time.Duration)
	DeletePrefix(prefix string)
}
