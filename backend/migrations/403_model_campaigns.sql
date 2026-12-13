-- Campaigns are opt-in. Dates in rules are inclusive Shanghai calendar dates.
CREATE TABLE model_campaigns (
    id bigserial PRIMARY KEY,
    enabled boolean NOT NULL DEFAULT false,
    rules jsonb NOT NULL,
    version integer NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE campaign_codes (
    code text PRIMARY KEY,
    campaign_id bigint NOT NULL REFERENCES model_campaigns(id),
    owner_id bigint NOT NULL REFERENCES users(id),
    UNIQUE (campaign_id, owner_id),
    UNIQUE (campaign_id, code)
);

CREATE TABLE campaign_members (
    id bigserial PRIMARY KEY,
    campaign_id bigint NOT NULL,
    code text NOT NULL,
    user_id bigint NOT NULL REFERENCES users(id),
    bound_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    paid numeric(20,2) NOT NULL DEFAULT 0,
    qq_hash text,
    qq_mask text,
    pin text,
    review text NOT NULL DEFAULT 'none' CHECK (review IN ('none','pending','approved','rejected')),
    reason text,
    reviewed_by bigint,
    reviewed_at timestamptz,
    qualified boolean NOT NULL DEFAULT false,
    FOREIGN KEY (campaign_id,code) REFERENCES campaign_codes(campaign_id,code),
    UNIQUE (campaign_id,user_id)
);
CREATE INDEX campaign_member_lookup ON campaign_members(user_id);
CREATE INDEX campaign_member_code ON campaign_members(code,qualified);
CREATE UNIQUE INDEX campaign_member_qq ON campaign_members(campaign_id,qq_hash) WHERE review='approved';

-- Capture only orders that settled while the event was open. A refund can
-- adjust an existing entry but must never qualify a skipped payment.
CREATE TABLE campaign_payments (
    member_id bigint NOT NULL REFERENCES campaign_members(id),
    order_id bigint NOT NULL,
    net numeric(20,2) NOT NULL CHECK(net>=0),
    PRIMARY KEY(member_id,order_id)
);

-- NULL code = manual, independent from reward milestones.
CREATE TABLE model_cards (
    id bigserial PRIMARY KEY,
    campaign_id bigint NOT NULL REFERENCES model_campaigns(id),
    user_id bigint NOT NULL REFERENCES users(id),
    code text REFERENCES campaign_codes(code),
    milestone integer,
    ordinal integer NOT NULL,
    issuer_id bigint,
    issue_key text,
    note text NOT NULL,
    model text NOT NULL,
    pay_percent integer NOT NULL CHECK(pay_percent BETWEEN 1 AND 99),
    hours integer NOT NULL CHECK(hours BETWEEN 1 AND 8760),
    cap numeric(20,8) CHECK(cap > 0),
    used numeric(20,8) NOT NULL DEFAULT 0 CHECK(used>=0 AND (cap IS NULL OR used<=cap)),
    issued_at timestamptz NOT NULL DEFAULT now(),
    valid_from timestamptz NOT NULL,
    valid_until timestamptz NOT NULL CHECK(valid_until>valid_from),
    activated_at timestamptz,
    ends_at timestamptz,
    revoked boolean NOT NULL DEFAULT false,
    UNIQUE(code,milestone,ordinal),
    UNIQUE(issuer_id,issue_key,ordinal)
);
CREATE INDEX model_card_wallet ON model_cards(user_id,id DESC);
CREATE INDEX model_card_active ON model_cards(user_id,model,ends_at) WHERE activated_at IS NOT NULL AND NOT revoked;
CREATE INDEX model_card_issued ON model_cards(campaign_id,id DESC);

CREATE TABLE model_card_charges (
    api_key_id bigint NOT NULL,
    request_id text NOT NULL,
    card_id bigint NOT NULL REFERENCES model_cards(id),
    saved numeric(20,8) NOT NULL CHECK(saved>0),
    PRIMARY KEY(api_key_id,request_id)
);

-- Both admin and milestone issuance freeze the same template at issuance.
CREATE FUNCTION campaign_issue(cid bigint, recipient bigint, n integer, origin text, goal integer,
                               actor bigint, token text, memo text) RETURNS void LANGUAGE sql AS $$
    INSERT INTO model_cards(campaign_id,user_id,code,milestone,ordinal,issuer_id,issue_key,note,
                            model,pay_percent,hours,cap,valid_from,valid_until)
    SELECT cid,recipient,origin,goal,i,actor,token,memo,rules->>'model',
        (rules->>'pay_percent')::int,(rules->>'hours')::int,nullif((rules->>'cap')::numeric,0),
        greatest(now(), (rules->>'valid_from')::date::timestamp AT TIME ZONE 'Asia/Shanghai'),
        coalesce(((rules->>'valid_to')::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai',
                 now() + (rules->>'days')::int * interval '24 hours')
    FROM model_campaigns CROSS JOIN generate_series(1,n) i WHERE id=cid
      AND coalesce((rules->>'valid_to')::date >= (now() AT TIME ZONE 'Asia/Shanghai')::date,true)
    ON CONFLICT DO NOTHING
$$;

-- Lock per inviter before recounting, so concurrent approvals cannot cross a
-- milestone twice. Refunds suspend the original cards, never mint replacements.
CREATE FUNCTION campaign_reconcile(origin text) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    c campaign_codes%ROWTYPE;
    cfg jsonb;
    hits integer;
    tier jsonb;
    goal integer;
BEGIN
    SELECT * INTO STRICT c FROM campaign_codes WHERE code=origin FOR UPDATE;
    SELECT rules INTO cfg FROM model_campaigns WHERE id=c.campaign_id;
    SELECT count(*) INTO hits FROM campaign_members WHERE code=origin AND qualified;
    FOR tier IN SELECT jsonb_array_elements(cfg->'tiers') LOOP
        goal := (tier->>'people')::int;
        UPDATE model_cards SET revoked = (hits < goal)
            WHERE code=origin AND milestone=goal AND revoked IS DISTINCT FROM (hits < goal);
        IF hits>=goal AND NOT EXISTS (SELECT 1 FROM model_cards WHERE code=origin AND milestone=goal) THEN
            PERFORM campaign_issue(c.campaign_id,c.owner_id,(tier->>'cards')::int,origin,goal,
                NULL,NULL,'满 '||goal||' 人奖励');
        END IF;
    END LOOP;
END $$;

-- PaymentOrder.pay_amount is settled fiat, refund_amount is credited USD.
-- Serialize payments and reviews on the same member, then lock the inviter.
CREATE FUNCTION campaign_payment_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    m record;
    net numeric;
    eligible boolean;
BEGIN
    IF NEW.order_type <> 'balance' OR NEW.status NOT IN ('COMPLETED','PARTIALLY_REFUNDED','REFUNDED')
       OR NEW.completed_at IS NULL OR upper(coalesce(nullif(NEW.provider_snapshot->>'currency',''),'CNY'))<>'CNY'
       OR (NEW.status='COMPLETED' AND TG_OP='UPDATE' AND OLD.completed_at IS NOT NULL) THEN
        RETURN NEW;
    END IF;
    FOR m IN SELECT p.*,c.rules,c.enabled FROM campaign_members p JOIN model_campaigns c ON c.id=p.campaign_id
        WHERE p.user_id=NEW.user_id AND NEW.created_at>=p.bound_at
        ORDER BY p.id FOR UPDATE OF p LOOP
        IF NEW.status='COMPLETED' THEN
            IF NOT m.enabled OR NEW.completed_at<m.bound_at OR NEW.pay_amount<=0 OR
               (NEW.completed_at AT TIME ZONE 'Asia/Shanghai')::date > (m.rules->>'end')::date THEN
                CONTINUE;
            END IF;
            INSERT INTO campaign_payments(member_id,order_id,net) VALUES(m.id,NEW.id,NEW.pay_amount)
                ON CONFLICT DO NOTHING;
        ELSE
            UPDATE campaign_payments SET net=CASE WHEN NEW.status='REFUNDED' THEN 0
                ELSE greatest(0,NEW.pay_amount-round(NEW.pay_amount*NEW.refund_amount/nullif(NEW.amount,0),2)) END
                WHERE member_id=m.id AND order_id=NEW.id;
        END IF;
        IF NOT FOUND THEN CONTINUE; END IF;
        SELECT sum(p.net) INTO net FROM campaign_payments p WHERE p.member_id=m.id;
        eligible := net >= (m.rules->>'payment')::numeric AND
            (m.review='approved' OR NOT (m.rules->>'qq')::boolean);
        UPDATE campaign_members SET paid=net,qualified=eligible WHERE id=m.id;
        IF m.qualified <> eligible THEN PERFORM campaign_reconcile(m.code); END IF;
    END LOOP;
    RETURN NEW;
END $$;

CREATE TRIGGER model_campaign_payment AFTER INSERT OR UPDATE OF status,refund_amount,completed_at ON payment_orders
FOR EACH ROW EXECUTE FUNCTION campaign_payment_changed();
