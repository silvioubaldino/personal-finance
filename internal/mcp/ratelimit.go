package mcp

import (
	"time"

	"personal-finance/internal/mcp/ratelimit"

	"github.com/google/uuid"
)

type rateLimiter = ratelimit.Limiter[uuid.UUID]

func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	return ratelimit.New[uuid.UUID](limit, window)
}
