-- Issued cards retain their terms; only manual grants may omit a campaign.
ALTER TABLE model_cards
    ALTER COLUMN campaign_id DROP NOT NULL,
    ADD COLUMN manual_spec jsonb,
    ADD CONSTRAINT model_cards_standalone CHECK (campaign_id IS NOT NULL OR
        (code IS NULL AND issuer_id IS NOT NULL AND issue_key IS NOT NULL AND manual_spec IS NOT NULL));
CREATE INDEX model_card_manual_history ON model_cards(id DESC) WHERE code IS NULL;
