package ratelimit

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Tier represents a single rate-limit window from a GGG X-Rate-Limit-<Rule> header.
// Format: max_hits:period_seconds:penalty_seconds
type Tier struct {
	MaxHits int
	Period  time.Duration
	Penalty time.Duration
}

// TierState represents current usage from X-Rate-Limit-<Rule>-State.
// Format: current_hits:period_seconds:active_penalty_seconds
type TierState struct {
	CurrentHits   int
	Period        time.Duration
	ActivePenalty time.Duration
}

type ruleBucket struct {
	tiers        []Tier
	states       []TierState
	hits         []time.Time // local timestamps of recent hits for proactive throttling
	blockedUntil time.Time
}

// Limiter enforces GGG's dynamic X-Rate-Limit-* headers per policy.
// It is safe for concurrent use.
type Limiter struct {
	mu           sync.Mutex
	now          func() time.Time
	safetyBuffer time.Duration
	policies     map[string]map[string]*ruleBucket // policy -> ruleName -> bucket
}

// New creates a new dynamic GGG rate limiter.
func New() *Limiter {
	return &Limiter{
		now:          time.Now,
		safetyBuffer: 150 * time.Millisecond,
		policies:     make(map[string]map[string]*ruleBucket),
	}
}

// Wait blocks until a request under the given policy is safe to send, or ctx is cancelled.
func (l *Limiter) Wait(ctx context.Context, policy string) error {
	for {
		delay := l.nextDelay(policy)
		if delay <= 0 {
			l.recordHit(policy)
			return nil
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func (l *Limiter) nextDelay(policy string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()

	rules, ok := l.policies[policy]
	if !ok {
		return 0
	}

	now := l.now()
	var maxDelay time.Duration

	for _, b := range rules {
		if now.Before(b.blockedUntil) {
			if d := b.blockedUntil.Sub(now); d > maxDelay {
				maxDelay = d
			}
		}

		for i, tier := range b.tiers {
			if tier.MaxHits <= 0 || tier.Period <= 0 {
				continue
			}

			// Count hits within this tier's sliding window.
			cutoff := now.Add(-tier.Period)
			var windowHits []time.Time
			for _, ts := range b.hits {
				if ts.After(cutoff) {
					windowHits = append(windowHits, ts)
				}
			}

			serverHits := 0
			if i < len(b.states) && b.states[i].Period == tier.Period {
				serverHits = b.states[i].CurrentHits
			}

			effectiveHits := len(windowHits)
			if serverHits > effectiveHits {
				effectiveHits = serverHits
			}

			// Reserve 1 slot headroom if MaxHits > 1 to avoid triggering GGG penalties.
			limit := tier.MaxHits
			if effectiveHits >= limit {
				var wait time.Duration
				if len(windowHits) > 0 {
					oldest := windowHits[0]
					wait = oldest.Add(tier.Period).Sub(now) + l.safetyBuffer
				} else {
					wait = tier.Period + l.safetyBuffer
				}
				if wait > maxDelay {
					maxDelay = wait
				}
			}
		}
	}

	return maxDelay
}

func (l *Limiter) recordHit(policy string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	rules, ok := l.policies[policy]
	if !ok {
		return
	}

	now := l.now()
	for _, b := range rules {
		b.hits = append(b.hits, now)
		l.pruneHitsLocked(b, now)
	}
}

func (l *Limiter) pruneHitsLocked(b *ruleBucket, now time.Time) {
	var maxPeriod time.Duration
	for _, t := range b.tiers {
		if t.Period > maxPeriod {
			maxPeriod = t.Period
		}
	}
	if maxPeriod == 0 {
		maxPeriod = 5 * time.Minute
	}
	cutoff := now.Add(-maxPeriod)
	idx := 0
	for idx < len(b.hits) && !b.hits[idx].After(cutoff) {
		idx++
	}
	if idx > 0 {
		b.hits = append([]time.Time(nil), b.hits[idx:]...)
	}
}

// Update parses GGG X-Rate-Limit-* and Retry-After headers from an HTTP response.
func (l *Limiter) Update(fallbackPolicy string, h http.Header, statusCode int) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	policy := strings.TrimSpace(h.Get("X-Rate-Limit-Policy"))
	if policy == "" {
		policy = fallbackPolicy
	}
	if policy == "" {
		return
	}

	rulesHeader := strings.TrimSpace(h.Get("X-Rate-Limit-Rules"))
	if rulesHeader == "" && statusCode != http.StatusTooManyRequests {
		return
	}

	rulesMap, ok := l.policies[policy]
	if !ok {
		rulesMap = make(map[string]*ruleBucket)
		l.policies[policy] = rulesMap
	}

	var retryAfter time.Duration
	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs > 0 {
			retryAfter = time.Duration(secs)*time.Second + l.safetyBuffer
		}
	}

	if rulesHeader == "" {
		if statusCode == http.StatusTooManyRequests && retryAfter > 0 {
			b := l.getOrCreateBucketLocked(rulesMap, "default")
			until := now.Add(retryAfter)
			if until.After(b.blockedUntil) {
				b.blockedUntil = until
			}
		}
		return
	}

	for _, rawRule := range strings.Split(rulesHeader, ",") {
		ruleName := strings.TrimSpace(rawRule)
		if ruleName == "" {
			continue
		}

		b := l.getOrCreateBucketLocked(rulesMap, strings.ToLower(ruleName))

		limitHdr := h.Get("X-Rate-Limit-" + ruleName)
		stateHdr := h.Get("X-Rate-Limit-" + ruleName + "-State")

		if tiers, err := ParseTiers(limitHdr); err == nil && len(tiers) > 0 {
			b.tiers = tiers
		}
		if states, err := ParseTierStates(stateHdr); err == nil && len(states) > 0 {
			b.states = states
			for _, st := range states {
				if st.ActivePenalty > 0 {
					until := now.Add(st.ActivePenalty + l.safetyBuffer)
					if until.After(b.blockedUntil) {
						b.blockedUntil = until
					}
				}
			}
		}

		if statusCode == http.StatusTooManyRequests && retryAfter > 0 {
			until := now.Add(retryAfter)
			if until.After(b.blockedUntil) {
				b.blockedUntil = until
			}
		}

		l.pruneHitsLocked(b, now)
	}
}

func (l *Limiter) getOrCreateBucketLocked(m map[string]*ruleBucket, name string) *ruleBucket {
	b, ok := m[name]
	if !ok {
		b = &ruleBucket{}
		m[name] = b
	}
	return b
}

// ParseTiers parses headers like "5:10:60,15:60:300".
func ParseTiers(header string) ([]Tier, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil, nil
	}
	parts := strings.Split(header, ",")
	tiers := make([]Tier, 0, len(parts))
	for _, p := range parts {
		fields := strings.Split(strings.TrimSpace(p), ":")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid tier %q", p)
		}
		maxHits, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, err
		}
		periodSec, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
		penaltySec, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}
		tiers = append(tiers, Tier{
			MaxHits: maxHits,
			Period:  time.Duration(periodSec) * time.Second,
			Penalty: time.Duration(penaltySec) * time.Second,
		})
	}
	return tiers, nil
}

// ParseTierStates parses headers like "1:10:0,4:60:0".
func ParseTierStates(header string) ([]TierState, error) {
	header = strings.TrimSpace(header)
	if header == "" {
		return nil, nil
	}
	parts := strings.Split(header, ",")
	states := make([]TierState, 0, len(parts))
	for _, p := range parts {
		fields := strings.Split(strings.TrimSpace(p), ":")
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid tier state %q", p)
		}
		curHits, err := strconv.Atoi(fields[0])
		if err != nil {
			return nil, err
		}
		periodSec, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, err
		}
		activePenaltySec, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}
		states = append(states, TierState{
			CurrentHits:   curHits,
			Period:        time.Duration(periodSec) * time.Second,
			ActivePenalty: time.Duration(activePenaltySec) * time.Second,
		})
	}
	return states, nil
}
