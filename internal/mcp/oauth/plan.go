package oauth

import (
	"context"
	"sync"
	"time"

	"personal-finance/internal/infrastructure/gateway"
	"personal-finance/internal/plataform/authentication"
	"personal-finance/pkg/log"
)

const (
	planCacheTTL      = time.Minute
	planLookupTimeout = 3 * time.Second
)

type ClaimsReader interface {
	GetUserClaims(ctx context.Context, userID string) (gateway.UserClaims, error)
}

type cachedClaims struct {
	claims    gateway.UserClaims
	fetchedAt time.Time
}

type Plans struct {
	reader ClaimsReader
	now    func() time.Time

	mu    sync.Mutex
	cache map[string]cachedClaims
}

func NewPlans(reader ClaimsReader, now func() time.Time) *Plans {
	return &Plans{reader: reader, now: now, cache: map[string]cachedClaims{}}
}

func (p *Plans) Plan(ctx context.Context, userID string) authentication.Plan {
	now := p.now()
	p.mu.Lock()
	entry, found := p.cache[userID]
	p.mu.Unlock()

	if !found || now.Sub(entry.fetchedAt) >= planCacheTTL {
		lookupCtx, cancel := context.WithTimeout(ctx, planLookupTimeout)
		defer cancel()
		claims, err := p.reader.GetUserClaims(lookupCtx, userID)
		if err != nil {
			log.ErrorContext(ctx, "mcp plan lookup failed", log.Err(err))
		} else {
			entry = cachedClaims{claims: claims, fetchedAt: now}
			p.mu.Lock()
			p.cache[userID] = entry
			p.mu.Unlock()
		}
	}

	return authentication.EffectivePlan(entry.claims.Plan, entry.claims.PlanExpiresAt, now)
}
