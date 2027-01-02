// Package flood slows down whoever sends far more requests than somebody at a screen ever does. Each process counts by itself
// and forgets on a restart, so the real limit is a little above the one that was set. See ADR-0093.
package flood

import (
	"math"
	"net/netip"
	"sync"
	"time"
)

// Limiter gives each key a minute's worth of requests at once, which fills again evenly.
type Limiter struct {
	perMinute float64
	now       func() time.Time

	mu      sync.Mutex
	buckets map[string]bucket
	swept   time.Time
}

type bucket struct {
	left float64
	at   time.Time
}

// New makes a limiter. Nothing is limited with 0.
func New(perMinute int) *Limiter {
	return &Limiter{perMinute: float64(perMinute), now: time.Now, buckets: map[string]bucket{}}
}

// Allow counts a request. When it is one too many, it says how long to wait.
func (l *Limiter) Allow(key string) (wait time.Duration, ok bool) {
	if l.perMinute <= 0 || key == "" {
		return 0, true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.swept) > time.Minute {
		// After a minute of silence a bucket is full, which is the same as none.
		for k, b := range l.buckets {
			if now.Sub(b.at) > time.Minute {
				delete(l.buckets, k)
			}
		}
		l.swept = now
	}
	b, known := l.buckets[key]
	if !known {
		b.left = l.perMinute
	} else {
		b.left = math.Min(l.perMinute, b.left+now.Sub(b.at).Minutes()*l.perMinute)
	}
	b.at = now
	if ok = b.left >= 1; ok {
		b.left--
	} else {
		wait = time.Duration((1 - b.left) / l.perMinute * float64(time.Minute))
	}
	l.buckets[key] = b
	return wait, ok
}

// Address is the key for a network address, or empty for one that stands for many people: our own web server, when nobody told
// us to believe what it says about its visitors. One household has a whole /64 of the newer addresses.
func Address(ip netip.Addr) string {
	if !ip.IsValid() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ""
	}
	if ip.Is6() {
		p, err := ip.Prefix(64)
		if err != nil {
			return ""
		}
		return p.String()
	}
	return ip.String()
}
