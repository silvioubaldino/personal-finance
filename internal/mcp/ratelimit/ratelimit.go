package ratelimit

import (
	"sync"
	"time"
)

const (
	sweepThreshold = 1024
	sweepEvery     = time.Second
)

type Limiter[K comparable] struct {
	mu        sync.Mutex
	limit     int
	window    time.Duration
	hits      map[K][]time.Time
	lastSweep time.Time
}

func New[K comparable](limit int, window time.Duration) *Limiter[K] {
	return &Limiter[K]{limit: limit, window: window, hits: map[K][]time.Time{}}
}

func (l *Limiter[K]) Allow(key K, now time.Time) bool {
	ok, _ := l.Check(key, now)
	return ok
}

func (l *Limiter[K]) Check(key K, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := now.Add(-l.window)
	h := l.hits[key]
	i := 0
	for i < len(h) && !h[i].After(cut) {
		i++
	}
	h = h[i:]
	if len(h) >= l.limit {
		l.hits[key] = h
		if len(h) == 0 {
			return false, l.window
		}
		return false, h[0].Add(l.window).Sub(now)
	}
	l.hits[key] = append(h, now)
	if len(l.hits) > sweepThreshold && now.Sub(l.lastSweep) >= sweepEvery {
		l.lastSweep = now
		for k, v := range l.hits {
			if len(v) == 0 || !v[len(v)-1].After(cut) {
				delete(l.hits, k)
			}
		}
	}
	return true, 0
}
