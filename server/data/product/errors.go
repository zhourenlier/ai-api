package product

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"project.com/data/product/ent"
)

// ErrUserCancelled 表示目标用户已注销，禁止继续登录或修改资料。
var ErrUserCancelled = errors.New("user already cancelled")

// UniqueConflictField 识别 PostgreSQL 唯一约束冲突对应的业务字段名（username / phone / email / oauth_open_id / plan_code / ios_product_id）。
func UniqueConflictField(err error) string {
	if err == nil {
		return ""
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return matchUniqueConstraintName(pgErr.ConstraintName)
	}
	if ent.IsConstraintError(err) {
		return matchUniqueConstraintName(err.Error())
	}
	return ""
}

// matchUniqueConstraintName 根据约束名或错误描述提取冲突的唯一字段语义名。
func matchUniqueConstraintName(text string) string {
	lower := strings.ToLower(text)
	switch {
	case strings.Contains(lower, "uq_plans_ios_product_id"), strings.Contains(lower, "ios_product_id"):
		return "ios_product_id"
	case strings.Contains(lower, "uq_plans_code"):
		return "plan_code"
	case strings.Contains(lower, "username"):
		return "username"
	case strings.Contains(lower, "phone"):
		return "phone"
	case strings.Contains(lower, "email"):
		return "email"
	case strings.Contains(lower, "open_id"), strings.Contains(lower, "oauth"):
		return "oauth_open_id"
	default:
		return ""
	}
}
