-- 管理员账号安全增强（ADMIN-SECURITY-001）：
-- 为 admins 增量添加 TOTP 两步验证密文、启用标志与密码最后修改时间，零破坏兼容存量账号。
ALTER TABLE "admins"
  ADD COLUMN IF NOT EXISTS "totp_secret_enc" text NOT NULL DEFAULT '',
  ADD COLUMN IF NOT EXISTS "totp_enabled" boolean NOT NULL DEFAULT false,
  ADD COLUMN IF NOT EXISTS "password_changed_at" timestamptz NULL;
