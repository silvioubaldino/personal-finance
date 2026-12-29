DROP TRIGGER IF EXISTS sync_money_cents ON movements;
DROP TRIGGER IF EXISTS sync_money_cents ON recurrent_movements;
DROP TRIGGER IF EXISTS sync_money_cents ON invoices;
DROP TRIGGER IF EXISTS sync_money_cents ON estimate_categories;
DROP TRIGGER IF EXISTS sync_money_cents ON estimate_sub_categories;
DROP TRIGGER IF EXISTS sync_money_cents ON wallets;
DROP TRIGGER IF EXISTS sync_money_cents ON credit_cards;
DROP FUNCTION IF EXISTS sync_money_cents();

ALTER TABLE movements DROP COLUMN IF EXISTS amount_cents;
ALTER TABLE recurrent_movements DROP COLUMN IF EXISTS amount_cents;
ALTER TABLE invoices DROP COLUMN IF EXISTS amount_cents;
ALTER TABLE estimate_categories DROP COLUMN IF EXISTS amount_cents;
ALTER TABLE estimate_sub_categories DROP COLUMN IF EXISTS amount_cents;
ALTER TABLE wallets DROP COLUMN IF EXISTS balance_cents, DROP COLUMN IF EXISTS initial_balance_cents;
ALTER TABLE credit_cards DROP COLUMN IF EXISTS credit_limit_cents;
