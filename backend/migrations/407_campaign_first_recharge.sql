-- Existing campaigns retain their cumulative, tier-based rules. Only explicit
-- first_recharge campaigns bind the reward to an individual member.
ALTER TABLE campaign_members ADD COLUMN first_order_id bigint;
ALTER TABLE model_cards ADD COLUMN invite_member_id bigint UNIQUE REFERENCES campaign_members(id);

-- Caller holds the member row lock. A refund affects this friend's card alone.
CREATE FUNCTION campaign_first_reward(mid bigint) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    UPDATE model_cards t SET revoked=NOT m.qualified
    FROM campaign_members m WHERE m.id=mid AND t.invite_member_id=m.id;
    IF FOUND THEN RETURN; END IF;

    INSERT INTO model_cards(campaign_id,user_id,code,invite_member_id,ordinal,note,
                            model,pay_percent,hours,cap,valid_from,valid_until)
    SELECT a.id,c.owner_id,c.code,m.id,1,'好友首充奖励',rules->>'model',
        (rules->>'pay_percent')::int,(rules->>'hours')::int,nullif((rules->>'cap')::numeric,0),
        greatest(now(),(rules->>'valid_from')::date::timestamp AT TIME ZONE 'Asia/Shanghai'),
        coalesce(((rules->>'valid_to')::date+1)::timestamp AT TIME ZONE 'Asia/Shanghai',
                 now() + (rules->>'days')::int * interval '24 hours')
    FROM campaign_members m JOIN campaign_codes c ON c.code=m.code
    JOIN model_campaigns a ON a.id=m.campaign_id
    WHERE m.id=mid AND m.qualified AND (rules->>'first_recharge')::boolean
      AND coalesce((rules->>'valid_to')::date >= (now() AT TIME ZONE 'Asia/Shanghai')::date,true)
    ON CONFLICT (invite_member_id) DO NOTHING;
END $$;

CREATE OR REPLACE FUNCTION campaign_payment_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    m record;
    net numeric;
    eligible boolean;
    first_only boolean;
BEGIN
    IF NEW.order_type <> 'balance' OR NEW.status NOT IN ('COMPLETED','PARTIALLY_REFUNDED','REFUNDED')
       OR NEW.completed_at IS NULL OR upper(coalesce(nullif(NEW.provider_snapshot->>'currency',''),'CNY'))<>'CNY'
       OR (NEW.status='COMPLETED' AND TG_OP='UPDATE' AND OLD.completed_at IS NOT NULL) THEN
        RETURN NEW;
    END IF;
    FOR m IN SELECT p.*,c.rules,c.enabled FROM campaign_members p JOIN model_campaigns c ON c.id=p.campaign_id
        WHERE p.user_id=NEW.user_id AND NEW.created_at>=p.bound_at
        ORDER BY p.id FOR UPDATE OF p LOOP
        first_only := coalesce((m.rules->>'first_recharge')::boolean,false);
        IF NEW.status='COMPLETED' THEN
            IF NEW.completed_at<m.bound_at OR NEW.pay_amount<=0 OR
               (NEW.completed_at AT TIME ZONE 'Asia/Shanghai')::date > (m.rules->>'end')::date THEN
                CONTINUE;
            END IF;
            -- A small, paused or subsequently refunded first settlement consumes
            -- the one opportunity. No later order can replace or top it up.
            IF first_only THEN
                IF m.first_order_id IS NOT NULL THEN CONTINUE; END IF;
                UPDATE campaign_members SET first_order_id=NEW.id WHERE id=m.id;
            END IF;
            IF NOT m.enabled THEN CONTINUE; END IF;
            INSERT INTO campaign_payments(member_id,order_id,net) VALUES(m.id,NEW.id,NEW.pay_amount)
                ON CONFLICT DO NOTHING;
        ELSE
            IF first_only AND m.first_order_id IS DISTINCT FROM NEW.id THEN CONTINUE; END IF;
            UPDATE campaign_payments SET net=CASE WHEN NEW.status='REFUNDED' THEN 0
                ELSE greatest(0,NEW.pay_amount-round(NEW.pay_amount*NEW.refund_amount/nullif(NEW.amount,0),2)) END
                WHERE member_id=m.id AND order_id=NEW.id;
        END IF;
        IF NOT FOUND THEN CONTINUE; END IF;
        SELECT sum(p.net) INTO net FROM campaign_payments p WHERE p.member_id=m.id
            AND (NOT first_only OR p.order_id=NEW.id);
        eligible := net >= (m.rules->>'payment')::numeric AND
            (m.review='approved' OR NOT (m.rules->>'qq')::boolean);
        UPDATE campaign_members SET paid=net,qualified=eligible WHERE id=m.id;
        IF m.qualified <> eligible THEN
            IF first_only THEN
                PERFORM campaign_first_reward(m.id);
            ELSE
                PERFORM campaign_reconcile(m.code);
            END IF;
        END IF;
    END LOOP;
    RETURN NEW;
END $$;
