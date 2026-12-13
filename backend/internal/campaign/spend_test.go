package campaign

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSpendRewardValidation(t *testing.T) {
	start := time.Date(2026, 12, 14, 10, 5, 27, 0, time.UTC)
	for name, change := range map[string]func(*SpendCampaign){
		"zero period":          func(a *SpendCampaign) { a.PeriodDays = 0 },
		"unbounded period":     func(a *SpendCampaign) { a.PeriodDays = 366 },
		"missing model":        func(a *SpendCampaign) { a.Model = " " },
		"empty window":         func(a *SpendCampaign) { a.EndsAt = start },
		"fractional timestamp": func(a *SpendCampaign) { a.StartsAt = start.Add(time.Millisecond) },
		"no tiers":             func(a *SpendCampaign) { a.Tiers = nil },
		"duplicate":            func(a *SpendCampaign) { a.Tiers[1].Amount = a.Tiers[0].Amount },
		"wrong direction":      func(a *SpendCampaign) { a.Tiers[1].PayPercent = 95 },
		"fractional cents":     func(a *SpendCampaign) { a.Tiers[0].Amount = 1.001 },
		"zero cap":             func(a *SpendCampaign) { a.Tiers[1].Cap = 0 },
		"expired on issue":     func(a *SpendCampaign) { a.Tiers[0].Seconds = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			a := SpendCampaign{Name: "Rewards", Model: "Test-Model", StartsAt: start, EndsAt: start.Add(time.Hour), PeriodDays: 3,
				Tiers: []SpendTier{{Amount: 1, PayPercent: 90, Seconds: 1, Cap: .25}, {Amount: 2, PayPercent: 80, Seconds: 3615, Cap: 1}}}
			require.NoError(t, a.validate())
			require.Equal(t, "test-model", a.Model)
			change(&a)
			require.Error(t, a.validate())
		})
	}
}
