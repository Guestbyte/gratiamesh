package llmgateway

import "time"

type ModelCache interface {
	Get(key string) ([]Model, bool)
	Set(key string, models []Model, ttl time.Duration)
	Invalidate(key string)
}
