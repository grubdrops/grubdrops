package main

import (
	"testing"
	"time"

	"github.com/grubdrops/grubdrops/internal/platform"
)

func TestLatestPrimeEnd(t *testing.T) {
	a := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	b := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	subs := []platform.Subscription{
		{Kind: platform.SubPrime, EndsAt: a},
		{Kind: platform.SubGift, EndsAt: b.Add(time.Hour)},
		{Kind: platform.SubPrime, EndsAt: b},
	}
	if got := latestPrimeEnd(subs); !got.Equal(b) {
		t.Fatalf("latestPrimeEnd = %v, want %v", got, b)
	}
	if !latestPrimeEnd(nil).IsZero() {
		t.Fatal("want zero")
	}
}
