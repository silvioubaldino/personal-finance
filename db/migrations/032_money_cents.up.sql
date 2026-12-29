ALTER TABLE movements ADD COLUMN amount_cents BIGINT;
ALTER TABLE recurrent_movements ADD COLUMN amount_cents BIGINT;
ALTER TABLE invoices ADD COLUMN amount_cents BIGINT;
ALTER TABLE estimate_categories ADD COLUMN amount_cents BIGINT;
ALTER TABLE estimate_sub_categories ADD COLUMN amount_cents BIGINT;
ALTER TABLE wallets ADD COLUMN balance_cents BIGINT, ADD COLUMN initial_balance_cents BIGINT;
ALTER TABLE credit_cards ADD COLUMN credit_limit_cents BIGINT;

CREATE FUNCTION sync_money_cents() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    old_row jsonb := '{}';
    new_row jsonb := to_jsonb(NEW);
    patch   jsonb := '{}';
    col     text;
    cents   bigint;
    changed boolean;
BEGIN
    IF TG_OP = 'UPDATE' THEN
        old_row := to_jsonb(OLD);
    END IF;

    FOREACH col IN ARRAY TG_ARGV LOOP
        IF TG_OP = 'INSERT' THEN
            changed := new_row ->> (col || '_cents') IS NOT NULL;
        ELSE
            changed := new_row ->> (col || '_cents') IS DISTINCT FROM old_row ->> (col || '_cents');
        END IF;

        IF changed THEN
            cents := (new_row ->> (col || '_cents'))::bigint;
        ELSIF TG_OP = 'INSERT' OR new_row ->> col IS DISTINCT FROM old_row ->> col THEN
            cents := round((new_row ->> col)::float8::numeric * 100)::bigint;
        ELSE
            CONTINUE;
        END IF;

        patch := patch || jsonb_build_object(col, cents / 100.0, col || '_cents', cents);
    END LOOP;

    RETURN jsonb_populate_record(NEW, patch);
END;
$$;

CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON movements
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('amount');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON recurrent_movements
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('amount');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON invoices
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('amount');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON estimate_categories
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('amount');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON estimate_sub_categories
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('amount');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON wallets
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('balance', 'initial_balance');
CREATE TRIGGER sync_money_cents BEFORE INSERT OR UPDATE ON credit_cards
    FOR EACH ROW EXECUTE FUNCTION sync_money_cents('credit_limit');

UPDATE movements SET amount_cents = round(amount::numeric * 100);
UPDATE recurrent_movements SET amount_cents = round(amount::numeric * 100);
UPDATE invoices SET amount_cents = round(amount::numeric * 100);
UPDATE estimate_categories SET amount_cents = round(amount::numeric * 100);
UPDATE estimate_sub_categories SET amount_cents = round(amount::numeric * 100);
UPDATE wallets SET balance_cents = round(balance::numeric * 100), initial_balance_cents = round(initial_balance::numeric * 100);
UPDATE credit_cards SET credit_limit_cents = round(credit_limit::numeric * 100);

ALTER TABLE movements ALTER COLUMN amount_cents SET NOT NULL;
ALTER TABLE recurrent_movements ALTER COLUMN amount_cents SET NOT NULL;
ALTER TABLE invoices ALTER COLUMN amount_cents SET NOT NULL;
ALTER TABLE estimate_categories ALTER COLUMN amount_cents SET NOT NULL;
ALTER TABLE estimate_sub_categories ALTER COLUMN amount_cents SET NOT NULL;
ALTER TABLE wallets ALTER COLUMN initial_balance_cents SET NOT NULL;
