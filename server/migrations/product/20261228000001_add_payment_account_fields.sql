-- Add payment account binding and last pay attempt columns to order tables
ALTER TABLE "temp_orders"
  ADD COLUMN IF NOT EXISTS "pay_account_id" bigint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS "last_pay_channel" smallint NOT NULL DEFAULT 0,
  ADD COLUMN IF NOT EXISTS "last_trade_type" character varying(24) NOT NULL DEFAULT '';

ALTER TABLE "orders"
  ADD COLUMN IF NOT EXISTS "pay_account_id" bigint NOT NULL DEFAULT 0;

ALTER TABLE "order_refunds"
  ADD COLUMN IF NOT EXISTS "pay_account_id" bigint NOT NULL DEFAULT 0;
