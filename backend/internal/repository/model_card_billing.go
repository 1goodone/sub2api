package repository

import (
	"context"
	"database/sql"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Run after request deduplication, in the same transaction as the balance
// and usage log. A replay retains its original observation time and quote.
func applyModelCard(ctx context.Context, tx *sql.Tx, cmd *service.UsageBillingCommand, at time.Time, result *service.UsageBillingApplyResult) error {
	if cmd.CardModel == "" || cmd.CardTokenCost <= 0 || cmd.BalanceCost <= 0 || cmd.SubscriptionID != nil || cmd.SubscriptionCost != 0 {
		return nil
	}
	err := tx.QueryRowContext(ctx, `WITH candidate AS (
    SELECT id,least(cap-used,trunc($4::numeric*(100-pay_percent)/100,8)) AS saving
    FROM model_cards
    WHERE user_id=$1 AND model=$2 AND NOT revoked
      AND activated_at IS NOT NULL AND activated_at<=$3 AND ends_at>$3
      AND (cap IS NULL OR used<cap)
    ORDER BY activated_at,id LIMIT 1 FOR UPDATE
 ), consumed AS (
    UPDATE model_cards c SET used=c.used+t.saving FROM candidate t
    WHERE c.id=t.id AND t.saving>0 RETURNING c.id,t.saving
 )
 INSERT INTO model_card_charges(api_key_id,request_id,card_id,saved)
 SELECT $5,$6,id,saving FROM consumed RETURNING saved`,
		cmd.UserID, cmd.CardModel, at, min(cmd.CardTokenCost, cmd.BalanceCost), cmd.APIKeyID, cmd.RequestID).Scan(&result.CardSaved)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	// TotalCost and AccountQuotaCost describe upstream usage. Only customer
	// charges and customer limits follow the capped discount.
	for _, v := range []*float64{&cmd.BalanceCost, &cmd.APIKeyQuotaCost, &cmd.APIKeyRateLimitCost, &cmd.PlatformQuotaCost} {
		if *v > 0 {
			*v = service.QuantizeUsageBillingAmount(max(0, *v-result.CardSaved))
		}
	}
	return nil
}
