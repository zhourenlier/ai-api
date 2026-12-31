-- 为管理员组增加全产品标志位与指定产品关联表（ADMIN-DATA-SCOPE-001）
ALTER TABLE "admin_roles"
  ADD COLUMN IF NOT EXISTS "all_products" BOOLEAN NOT NULL DEFAULT TRUE;

CREATE TABLE IF NOT EXISTS "admin_group_products" (
  "group_id"   BIGINT NOT NULL REFERENCES "admin_roles"("id") ON DELETE CASCADE,
  "product_id" BIGINT NOT NULL REFERENCES "products"("id") ON DELETE CASCADE,
  PRIMARY KEY ("group_id", "product_id")
);

CREATE INDEX IF NOT EXISTS "idx_admin_group_products_product_id"
  ON "admin_group_products" ("product_id");
