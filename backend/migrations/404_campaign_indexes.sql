-- A settled order belongs to one invitation only, even when concurrent
-- workers run different application versions during a rolling upgrade.
CREATE UNIQUE INDEX campaign_payment_once ON campaign_payments(order_id);

-- Most members are not waiting for review. Keep the inbox and counts small.
CREATE INDEX campaign_pending_page ON campaign_members(campaign_id,id DESC) WHERE review='pending';
CREATE INDEX campaign_members_page ON campaign_members(campaign_id,id DESC);
CREATE INDEX campaign_manual_page ON model_cards(campaign_id,id DESC) WHERE code IS NULL;
