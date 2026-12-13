package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

func walletUsage(cmd *service.UsageBillingCommand) bool {
	return cmd.BalanceCost > 0 && cmd.SubscriptionID == nil && cmd.SubscriptionCost == 0
}

// After deduplication, combine the staged log check and rewards in one round trip.
// A conflict rolls back both the claim and all reward mutations.
func applyModelCard(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, at time.Time, result *service.UsageBillingApplyResult, checkLog bool) error {
	const check = `SELECT EXISTS(SELECT 1 FROM usage_logs WHERE request_id=$1 AND api_key_id=$2)`
	var exists bool
	if walletUsage(cmd) {
		query := "SELECT false"
		if checkLog {
			query = check
		}
		err := tx.QueryRowContext(ctx, query+`, settle_model_rewards($3,$2,$1,$4,$5,$6,$7)`, cmd.RequestID, cmd.APIKeyID, cmd.UserID,
			cmd.CardModel, cmd.CardTokenCost, cmd.BalanceCost, at).Scan(&exists, &result.CardSaved)
		if err != nil {
			return err
		}
	} else if checkLog {
		if err := tx.QueryRowContext(ctx, check, cmd.RequestID, cmd.APIKeyID).Scan(&exists); err != nil {
			return err
		}
	}
	if exists {
		return service.ErrUsageBillingRequestConflict
	}
	applyCardSaving(cmd, result.CardSaved)
	return nil
}

func applyCardSaving(cmd *service.UsageBillingCommand, saving float64) {
	if saving <= 0 {
		return
	}
	// Upstream totals remain unchanged. Only customer charges and limits follow the discount.
	for _, v := range []*float64{&cmd.BalanceCost, &cmd.APIKeyQuotaCost, &cmd.APIKeyRateLimitCost, &cmd.PlatformQuotaCost} {
		if *v > 0 {
			*v = service.QuantizeUsageBillingAmount(max(0, *v-saving))
		}
	}
}
