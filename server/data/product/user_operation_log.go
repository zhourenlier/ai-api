package product

import (
	"context"
	"strings"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/useroperationlog"
)

// CreateUserOperationLogInput 描述写入单条用户操作或注销备份日志所需的全部字段。
type CreateUserOperationLogInput struct {
	UserID       int
	Type         int
	OperatorType int
	OperatorID   int
	Params       map[string]any
	IP           string
}

// UserOperationLogProvider 封装单个产品子库 user_operation_logs 表的只追加写入与游标分页查询。
type UserOperationLogProvider struct {
	client *ent.Client
}

// Create 在当前产品子库追加一条用户操作日志（严禁传入密码与哈希）。
func (p *UserOperationLogProvider) Create(ctx context.Context, input CreateUserOperationLogInput) (*ent.UserOperationLog, error) {
	builder := p.client.UserOperationLog.Create().
		SetUserID(input.UserID).
		SetType(input.Type).
		SetOperatorType(input.OperatorType).
		SetOperatorID(input.OperatorID)
	if len(input.Params) > 0 {
		builder.SetParams(input.Params)
	}
	if ip := strings.TrimSpace(input.IP); ip != "" {
		builder.SetIP(ip)
	}
	return builder.Save(ctx)
}

// ListByUser 按用户 ID 与日志 ID 倒序游标分页查询操作日志，返回列表、下一页游标与是否还有更多数据。
func (p *UserOperationLogProvider) ListByUser(ctx context.Context, userID, cursorID, limit int) ([]*ent.UserOperationLog, int, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	query := p.client.UserOperationLog.Query().Where(useroperationlog.UserIDEQ(userID))
	if cursorID > 0 {
		query = query.Where(useroperationlog.IDLT(cursorID))
	}
	items, err := query.Order(useroperationlog.ByID(sql.OrderDesc())).Limit(limit + 1).All(ctx)
	if err != nil {
		return nil, 0, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	nextCursor := 0
	if hasMore && len(items) > 0 {
		nextCursor = items[len(items)-1].ID
	}
	return items, nextCursor, hasMore, nil
}
