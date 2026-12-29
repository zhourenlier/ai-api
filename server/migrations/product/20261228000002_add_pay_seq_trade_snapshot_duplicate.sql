-- Add persistent pay_seq to temp_orders, merchant/out_trade_no/duplicate snapshot columns and indexes to orders
DO $$
BEGIN
  IF EXISTS (
    SELECT 1
      FROM "orders"
     WHERE "channel_trade_no" <> ''
     GROUP BY "pay_channel", "channel_trade_no"
    HAVING count(*) > 1
  ) THEN
    RAISE EXCEPTION 'duplicate (pay_channel, channel_trade_no) rows detected in orders; resolve conflicts before migrating';
  END IF;
END $$;

ALTER TABLE "temp_orders"
  ADD COLUMN IF NOT EXISTS "pay_seq" smallint NOT NULL DEFAULT 0;

ALTER TABLE "orders"
  ADD COLUMN IF NOT EXISTS "pay_mch_id" character varying(64) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS "channel_out_trade_no" character varying(64) NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS "duplicate_of_order_no" character varying(40) NOT NULL DEFAULT '';

UPDATE "orders"
   SET "channel_out_trade_no" = "order_no"
 WHERE "pay_channel" IN (2, 3)
   AND "channel_out_trade_no" = '';

CREATE UNIQUE INDEX IF NOT EXISTS "uq_orders_channel_trade"
  ON "orders" ("pay_channel", "channel_trade_no")
  WHERE "channel_trade_no" <> '';

CREATE INDEX IF NOT EXISTS "idx_orders_channel_out_trade_no"
  ON "orders" ("channel_out_trade_no")
  WHERE "channel_out_trade_no" <> '';

CREATE INDEX IF NOT EXISTS "idx_orders_duplicate_of"
  ON "orders" ("duplicate_of_order_no")
  WHERE "duplicate_of_order_no" <> '';

CREATE INDEX IF NOT EXISTS "idx_orders_pay_mch_id"
  ON "orders" ("pay_mch_id", "paid_at")
  WHERE "pay_mch_id" <> '';
