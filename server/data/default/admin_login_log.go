package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/adminloginlog"
	"time"
)

type AdminLoginLogProvider struct{ data *Data }

// NewAdminLoginLogProvider 创建登录日志表的数据访问 Provider。
func NewAdminLoginLogProvider(data *Data) *AdminLoginLogProvider {
	return &AdminLoginLogProvider{data: data}
}

type LoginLogInput struct {
	AdminID                                                   *int
	Username, Event, Result, Reason, RequestID, IP, UserAgent string
}

// Create 写入登录、登出或认证失败日志，调用方不得传入密码或 JWT。
func (p *AdminLoginLogProvider) Create(ctx context.Context, input LoginLogInput) error {
	create := p.data.client.AdminLoginLog.Create().SetUsername(input.Username).SetEvent(input.Event).SetResult(input.Result).SetReason(input.Reason).SetRequestID(input.RequestID).SetIP(input.IP).SetUserAgent(input.UserAgent)
	if input.AdminID != nil {
		create.SetAdminID(*input.AdminID)
	}
	return create.Exec(ctx)
}

// List 按用户名和结果分页查询登录日志。
func (p *AdminLoginLogProvider) List(ctx context.Context, username, result string, page Page) ([]*ent.AdminLoginLog, int, error) {
	page = page.normalized()
	q := p.data.client.AdminLoginLog.Query()
	if username != "" {
		q.Where(adminloginlog.UsernameContainsFold(username))
	}
	if result != "" {
		q.Where(adminloginlog.ResultEQ(result))
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := q.Order(ent.Desc(adminloginlog.FieldID)).Offset(page.Offset()).Limit(page.PageSize).All(ctx)
	return items, total, err
}

// PurgeBefore 删除保留期外的登录日志，调用方负责提供受控保留时间。
func (p *AdminLoginLogProvider) PurgeBefore(ctx context.Context, before time.Time) (int, error) {
	return p.data.client.AdminLoginLog.Delete().Where(adminloginlog.CreatedAtLT(before)).Exec(ctx)
}
