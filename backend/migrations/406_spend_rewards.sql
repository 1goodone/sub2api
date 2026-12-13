-- Separate from invitation events: no registration/code, payment or QQ state.
CREATE TABLE spend_campaigns (
    id bigserial PRIMARY KEY,
    name text NOT NULL,
    model text NOT NULL,
    starts_at timestamptz NOT NULL,
    ends_at timestamptz NOT NULL CHECK (ends_at > starts_at),
    period_days integer NOT NULL CHECK (period_days BETWEEN 1 AND 365),
    tiers jsonb NOT NULL CHECK (jsonb_array_length(tiers) BETWEEN 1 AND 8),
    enabled boolean NOT NULL DEFAULT false,
    locked boolean NOT NULL DEFAULT false,
    version integer NOT NULL DEFAULT 1
);
CREATE INDEX spend_campaign_active ON spend_campaigns(ends_at) WHERE enabled;

CREATE TABLE spend_progress (
    campaign_id bigint NOT NULL REFERENCES spend_campaigns(id),
    user_id bigint NOT NULL REFERENCES users(id),
    period_start date NOT NULL,
    spent numeric(26,8) NOT NULL CHECK(spent >= 0),
    PRIMARY KEY(campaign_id, user_id, period_start)
);

ALTER TABLE model_cards
    ADD COLUMN spend_id bigint REFERENCES spend_campaigns(id),
    ADD COLUMN spend_period date,
    DROP CONSTRAINT model_cards_standalone,
    ADD CONSTRAINT model_cards_origin CHECK (
        (spend_id IS NULL AND spend_period IS NULL AND (campaign_id IS NOT NULL OR
           (code IS NULL AND issuer_id IS NOT NULL AND issue_key IS NOT NULL AND manual_spec IS NOT NULL)))
        OR (spend_id IS NOT NULL AND spend_period IS NOT NULL AND campaign_id IS NULL
            AND code IS NULL AND issuer_id IS NULL AND milestone IS NOT NULL
            AND activated_at IS NOT NULL AND ends_at IS NOT NULL AND ends_at > activated_at)
    );
CREATE UNIQUE INDEX spend_card_once ON model_cards(spend_id,user_id,spend_period,milestone) WHERE spend_id IS NOT NULL;
CREATE INDEX model_card_direct_history ON model_cards(id DESC) WHERE code IS NULL AND spend_id IS NULL;

-- The first (possibly short) day is counted as day one. Periods never slide.
CREATE FUNCTION spend_period_start(first_at timestamptz, days integer, at_time timestamptz)
RETURNS date LANGUAGE sql IMMUTABLE STRICT AS $$
    SELECT first_day + ((local_day - first_day) / days) * days
    FROM (SELECT (first_at AT TIME ZONE 'Asia/Shanghai')::date first_day,
                 (at_time AT TIME ZONE 'Asia/Shanghai')::date local_day) d
$$;

-- Called only after the durable request claim, in the same transaction as
-- the wallet debit. Select before earning: a request cannot discount itself.
CREATE FUNCTION settle_model_rewards(uid bigint, key_id bigint, req text, target text,
                                     tokens numeric, charge numeric, observed timestamptz)
RETURNS numeric LANGUAGE plpgsql AS $$
DECLARE
    saving numeric := 0;
    event spend_campaigns%ROWTYPE;
    bucket date;
    total numeric;
    issued timestamptz;
BEGIN
    IF tokens > 0 AND target <> '' AND EXISTS (
        SELECT 1 FROM model_cards WHERE user_id=uid AND model=target AND NOT revoked
        AND activated_at IS NOT NULL AND activated_at<=observed AND ends_at>observed AND (cap IS NULL OR used<cap)
    ) THEN
        -- Lock in a stable order before ranking. A concurrent charge may have
        -- exhausted a previously better card while this statement was waiting.
        WITH available AS MATERIALIZED (
            SELECT id, ends_at, least(cap-used,trunc(least(tokens,charge)*(100-pay_percent)/100,8)) discount
            FROM model_cards WHERE user_id=uid AND model=target AND NOT revoked
              AND activated_at IS NOT NULL AND activated_at<=observed AND ends_at>observed
              AND (cap IS NULL OR used<cap)
            ORDER BY id FOR UPDATE
        ), best AS (
            SELECT id,discount FROM available WHERE discount>0
            ORDER BY discount DESC, ends_at, id LIMIT 1
        ), consumed AS (
            UPDATE model_cards c SET used=c.used+b.discount FROM best b
            WHERE c.id=b.id RETURNING c.id,b.discount
        )
        INSERT INTO model_card_charges(api_key_id,request_id,card_id,saved)
        SELECT key_id,req,id,discount FROM consumed RETURNING saved INTO saving;
        saving := coalesce(saving,0);
    END IF;

    FOR event IN SELECT * FROM spend_campaigns
        WHERE enabled AND starts_at<=observed AND ends_at>observed ORDER BY id
    LOOP
        bucket := spend_period_start(event.starts_at,event.period_days,observed);
        INSERT INTO spend_progress(campaign_id,user_id,period_start,spent)
        VALUES (event.id,uid,bucket,charge-saving)
        ON CONFLICT (campaign_id,user_id,period_start) DO UPDATE
        SET spent=spend_progress.spent+excluded.spent
        RETURNING spent INTO total;

        IF total < (event.tiers->0->>'amount')::numeric OR
           total-(charge-saving) >= (event.tiers->-1->>'amount')::numeric THEN
            CONTINUE;
        END IF;
        issued := clock_timestamp();
        INSERT INTO model_cards(spend_id,spend_period,user_id,milestone,ordinal,note,
            model,pay_percent,hours,cap,issued_at,valid_from,valid_until,activated_at,ends_at)
        SELECT event.id,bucket,uid,idx,1,event.name,event.model,
            (t->>'pay_percent')::int,ceil((t->>'seconds')::numeric/3600)::int,
            (t->>'cap')::numeric,issued,issued,issued+duration,issued,issued+duration
        FROM jsonb_array_elements(event.tiers) WITH ORDINALITY tier(t,idx)
        CROSS JOIN LATERAL (SELECT (t->>'seconds')::int * interval '1 second' AS duration) d
        WHERE (t->>'amount')::numeric > total-(charge-saving) AND (t->>'amount')::numeric <= total
        ON CONFLICT (spend_id,user_id,spend_period,milestone) WHERE spend_id IS NOT NULL DO NOTHING;
    END LOOP;
    RETURN saving;
END
$$;
