//go:build integration

package campaign_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/campaign"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestSpendRewards(t *testing.T) {
	dsn := os.Getenv("CAMPAIGN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires dedicated CAMPAIGN_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer db.Close()
	ctx := context.Background()
	var dbname string
	require.NoError(t, db.QueryRow("SELECT current_database()").Scan(&dbname))
	require.True(t, strings.HasSuffix(dbname, "_campaign_test"))
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	svc := campaign.Service{DB: db}
	id := func(q string, args ...any) int64 {
		t.Helper()
		var n int64
		require.NoError(t, db.QueryRow(q, args...).Scan(&n))
		return n
	}
	uid := id("INSERT INTO users(email,password_hash,balance) VALUES($1,'-',100) RETURNING id", fmt.Sprintf("sp-%d@test.invalid", time.Now().UnixNano()))
	// A short first day counts. Midnight on the fourth calendar day resets a three-day period.
	require.EqualValues(t, 1, id(`SELECT (
		spend_period_start('2026-12-14 15:05:30+08',3,'2026-12-16 23:59:59+08')='2026-12-14' AND
		spend_period_start('2026-12-14 15:05:30+08',3,'2026-12-17 00:00:00+08')='2026-12-17'
	)::int`))
	key := id("INSERT INTO api_keys(user_id,key,name) VALUES($1,$2,'test') RETURNING id", uid, fmt.Sprint("sp-", uid))
	now := time.Now().UTC().Truncate(time.Second)
	model := fmt.Sprint("test-spend-", uid)
	a := campaign.SpendCampaign{Name: "test spend", Model: model, PeriodDays: 1, Enabled: true,
		StartsAt: now.Add(-48 * time.Hour), EndsAt: now.Add(time.Hour), Tiers: []campaign.SpendTier{
			{Amount: 5, PayPercent: 90, Seconds: 3601, Cap: 1}, {Amount: 10, PayPercent: 80, Seconds: 1800, Cap: 1}}}
	a.ID, err = svc.SaveSpend(ctx, a)
	require.NoError(t, err)
	defer db.Exec("UPDATE spend_campaigns SET enabled=false WHERE id=$1", a.ID)
	_, err = db.Exec("SELECT settle_model_rewards($1,$2,'outside','other',0,15,$3)", uid, key, a.EndsAt)
	require.NoError(t, err)
	require.Zero(t, id("SELECT count(*) FROM spend_progress WHERE campaign_id=$1", a.ID))
	a.Version = 1
	a.PeriodDays = 2
	_, err = svc.SaveSpend(ctx, a)
	require.Error(t, err)
	a.PeriodDays = 1
	repo := repository.NewUsageBillingRepository(nil, db)
	bill := func(req string, m string, cost float64) (*service.UsageBillingApplyResult, error) {
		return repo.Apply(ctx, &service.UsageBillingCommand{UserID: uid, APIKeyID: key, RequestID: req, Model: m, CardModel: m, CardTokenCost: cost, BalanceCost: cost})
	}
	result, err := bill("cross", "other", 10)
	require.NoError(t, err)
	require.Zero(t, result.CardSaved)
	require.EqualValues(t, 2, id("SELECT count(*) FROM model_cards WHERE spend_id=$1", a.ID))
	first := id("SELECT id FROM model_cards WHERE spend_id=$1 AND ends_at=activated_at+interval '3601 seconds'", a.ID)
	require.Error(t, svc.Activate(ctx, uid, first))
	require.EqualValues(t, 0, id(`SELECT (100*settle_model_rewards($1,$2,'at-expiry',$3,1,1,
	 (SELECT ends_at FROM model_cards WHERE id=$4)))::int`, uid, key, model, first))
	require.EqualValues(t, 0, id("SELECT count(*) FROM model_cards WHERE user_id=$1 AND issuer_id IS NOT NULL", uid))

	manual := campaign.Grant{UserID: uid, Card: &campaign.CardSpec{Model: model, PayPercent: 50, Hours: 1, Cap: .55, Days: 1}, Note: "priority", Count: 1}
	require.NoError(t, svc.Grant(ctx, uid, 0, "priority-test", manual))
	card := id("SELECT id FROM model_cards WHERE user_id=$1 AND issuer_id IS NOT NULL", uid)
	require.NoError(t, svc.Activate(ctx, uid, card))
	result, err = bill("best", model, 1)
	require.NoError(t, err)
	require.Equal(t, .50, result.CardSaved)
	result, err = bill("capped", model, 1)
	require.NoError(t, err)
	require.Equal(t, .20, result.CardSaved)
	// Duplicated requests must neither spend the cap nor advance the progress twice.
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		go func(i int) { _, err := bill(fmt.Sprintf("c-%d", i%4), model, 1); errs <- err }(i)
	}
	for range 8 {
		require.NoError(t, <-errs)
	}
	require.EqualValues(t, 2, id("SELECT count(*) FROM model_cards WHERE spend_id=$1", a.ID))
	require.EqualValues(t, 1450, id("SELECT (spent*100)::int FROM spend_progress WHERE campaign_id=$1 AND user_id=$2", a.ID, uid))
	require.EqualValues(t, 8550, id("SELECT (balance*100)::int FROM users WHERE id=$1", uid))
	require.EqualValues(t, 50, id("SELECT (used*100)::int FROM model_cards WHERE id=$1", card))
	report, err := svc.User(ctx, uid)
	require.NoError(t, err)
	var data struct{ Spend []struct{ Spent float64 } }
	require.NoError(t, json.Unmarshal(report, &data))
	require.NotEmpty(t, data.Spend)
	require.EqualValues(t, 14.5, data.Spend[0].Spent)
	history, err := svc.Admin(ctx, campaign.AdminQuery{View: "manual"})
	require.NoError(t, err)
	require.NotContains(t, string(history), "test spend")
	admin, err := svc.SpendAdmin(ctx)
	require.NoError(t, err)
	require.Contains(t, string(admin), "test spend")
	_, err = db.Exec("SELECT settle_model_rewards($1,$2,'past','other',0,5,$3)", uid, key, now.Add(-24*time.Hour))
	require.NoError(t, err)
	require.EqualValues(t, 3, id("SELECT count(*) FROM model_cards WHERE spend_id=$1", a.ID))
	a.Enabled = false
	_, err = svc.SaveSpend(ctx, a)
	require.NoError(t, err)
	result, err = bill("fallback", model, 1)
	require.NoError(t, err)
	require.Equal(t, .1, result.CardSaved)
	require.EqualValues(t, 1950, id("SELECT (sum(spent)*100)::int FROM spend_progress WHERE campaign_id=$1", a.ID))
}
