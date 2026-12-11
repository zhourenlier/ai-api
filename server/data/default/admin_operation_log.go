package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/adminoperationlog"
	"time"
)

type AdminOperationLogProvider struct{ data *Data }

// NewAdminOperationLogProvider 创建操作审计日志表的数据访问 Provider。
func NewAdminOperationLogProvider(data *Data) *AdminOperationLogProvider {
	return &AdminOperationLogProvider{data: data}
}

type OperationLogInput struct {
	AdminID                                                                                                                 *int
	ActorUsername, PermissionCode, Action, TargetType, TargetID, RequestID, IP, UserAgent, Result, ErrorCode, ChangeSummary string
	DurationMS                                                                                                              int64
}

// Create 写入脱敏后的管理员操作审计记录。
func (p *AdminOperationLogProvider) Create(ctx context.Context, input OperationLogInput) error {
	create := p.data.client.AdminOperationLog.Create().SetActorUsername(input.ActorUsername).SetPermissionCode(input.PermissionCode).SetAction(input.Action).SetTargetType(input.TargetType).SetTargetID(input.TargetID).SetRequestID(input.RequestID).SetIP(input.IP).SetUserAgent(input.UserAgent).SetResult(input.Result).SetErrorCode(input.ErrorCode).SetDurationMs(input.DurationMS).SetChangeSummary(input.ChangeSummary)
	if input.AdminID != nil {
		create.SetAdminID(*input.AdminID)
	}
	return create.Exec(ctx)
}

// List 按动作和结果分页查询操作审计日志。
func (p *AdminOperationLogProvider) List(ctx context.Context, action, result string, page Page) ([]*ent.AdminOperationLog, int, error) {
	page = page.normalized()
	q := p.data.client.AdminOperationLog.Query()
	if action != "" {
		q.Where(adminoperationlog.ActionEQ(action))
	}
	if result != "" {
		q.Where(adminoperationlog.ResultEQ(result))
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := q.Order(ent.Desc(adminoperationlog.FieldID)).Offset(page.Offset()).Limit(page.PageSize).All(ctx)
	return items, total, err
}

// Get 按标识查询单条操作审计日志。
func (p *AdminOperationLogProvider) Get(ctx context.Context, id int) (*ent.AdminOperationLog, error) {
	return p.data.client.AdminOperationLog.Get(ctx, id)
}

// PurgeBefore 删除保留期外的操作审计日志，调用方负责提供受控保留时间。
func (p *AdminOperationLogProvider) PurgeBefore(ctx context.Context, before time.Time) (int, error) {
	return p.data.client.AdminOperationLog.Delete().Where(adminoperationlog.CreatedAtLT(before)).Exec(ctx)
}
