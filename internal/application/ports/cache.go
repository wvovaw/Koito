package ports

import "time"

type Cache interface {
	Get(key string) (any, bool)
	Set(key string, value any, expiration ...time.Duration)
	DeletePrefix(prefix string)
}
