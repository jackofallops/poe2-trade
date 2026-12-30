package ratelimit

import (
	"context"
	"net/http"
	"testing"
	"time"
)

func TestParseTiersAndStates(t *testing.T) {
	tiers, err := ParseTiers("5:10:60,15:60:300")
	if err != nil {
		t.Fatalf("ParseTiers failed: %v", err)
	}
	if len(tiers) != 2 {
		t.Fatalf("expected 2 tiers, got %d", len(tiers))
	}
	if tiers[0].MaxHits != 5 || tiers[0].Period != 10*time.Second || tiers[0].Penalty != 60*time.Second {
		t.Errorf("unexpected tier[0]: %+v", tiers[0])
	}
	if tiers[1].MaxHits != 15 || tiers[1].Period != 60*time.Second || tiers[1].Penalty != 300*time.Second {
		t.Errorf("unexpected tier[1]: %+v", tiers[1])
	}

	states, err := ParseTierStates("2:10:0,14:60:30")
	if err != nil {
		t.Fatalf("ParseTierStates failed: %v", err)
	}
	if len(states) != 2 {
		t.Fatalf("expected 2 states, got %d", len(states))
	}
	if states[1].CurrentHits != 14 || states[1].ActivePenalty != 30*time.Second {
		t.Errorf("unexpected state[1]: %+v", states[1])
	}
}

func TestLimiterRespectsRetryAfterAndContextCancel(t *testing.T) {
	l := New()
	base := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return base }

	h := http.Header{}
	h.Set("X-Rate-Limit-Policy", "trade-search-request-limit")
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "5:10:60")
	h.Set("X-Rate-Limit-Ip-State", "5:10:0")
	h.Set("Retry-After", "5")

	l.Update("trade-search-request-limit", h, http.StatusTooManyRequests)

	delay := l.nextDelay("trade-search-request-limit")
	if delay < 5*time.Second {
		t.Fatalf("expected delay >= 5s after 429, got %v", delay)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := l.Wait(ctx, "trade-search-request-limit"); err == nil {
		t.Fatalf("expected context deadline exceeded, got nil")
	}
}

func TestLimiterAllowsRequestsUnderLimit(t *testing.T) {
	l := New()
	h := http.Header{}
	h.Set("X-Rate-Limit-Policy", "trade-fetch-request-limit")
	h.Set("X-Rate-Limit-Rules", "Ip")
	h.Set("X-Rate-Limit-Ip", "6:4:10")
	h.Set("X-Rate-Limit-Ip-State", "1:4:0")

	l.Update("trade-fetch-request-limit", h, http.StatusOK)

	if err := l.Wait(context.Background(), "trade-fetch-request-limit"); err != nil {
		t.Fatalf("expected immediate pass, got %v", err)
	}
}
