package data

import (
	"context"
	"time"

	"project.com/data/default/ent"
	"project.com/data/default/ent/admin"
	sharedmodel "project.com/model"
)

type AdminProvider struct{ data *Data }

// NewAdminProvider 创建管理员表的数据访问 Provider。
func NewAdminProvider(data *Data) *AdminProvider { return &AdminProvider{data: data} }

type AdminInput struct {
	Username, DisplayName, PasswordHash string
	Status                              int
	GroupIDs                            []int
}
type Page struct{ Page, PageSize int }

// Offset 计算分页查询的安全偏移量。
func (p Page) Offset() int { return (p.Page - 1) * p.PageSize }

// normalized 规范分页参数，避免无效页码进入数据库查询。
func (p Page) normalized() Page {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 100 {
		p.PageSize = 100
	}
	return p
}

// FindByUsername 按用户名查询未删除管理员及其权限与产品范围关联。
func (p *AdminProvider) FindByUsername(ctx context.Context, username string) (*ent.Admin, error) {
	return p.data.client.Admin.Query().Where(admin.UsernameEQ(username)).WithGroups(func(q *ent.AdminGroupQuery) { q.WithPermissions().WithProducts() }).Only(ctx)
}

// Get 按标识查询管理员及其权限与产品范围关联。
func (p *AdminProvider) Get(ctx context.Context, id int) (*ent.Admin, error) {
	return p.data.client.Admin.Query().Where(admin.IDEQ(id), admin.DeletedAtIsNil()).WithGroups(func(q *ent.AdminGroupQuery) { q.WithPermissions().WithProducts() }).Only(ctx)
}

// FindNamesByIDs 批量按管理员主键查询显示名（优先 DisplayName，缺失时回退 Username），避免操作日志列表出现 N+1 查询。
func (p *AdminProvider) FindNamesByIDs(ctx context.Context, ids []int) (map[int]string, error) {
	names := make(map[int]string, len(ids))
	if len(ids) == 0 {
		return names, nil
	}
	items, err := p.data.client.Admin.Query().Where(admin.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		label := item.DisplayName
		if label == "" {
			label = item.Username
		}
		names[item.ID] = label
	}
	return names, nil
}

// List 按筛选条件分页列出未删除管理员。
func (p *AdminProvider) List(ctx context.Context, username string, status *int, page Page) ([]*ent.Admin, int, error) {
	page = page.normalized()
	q := p.data.client.Admin.Query().Where(admin.DeletedAtIsNil())
	if username != "" {
		q.Where(admin.UsernameContainsFold(username))
	}
	if status != nil {
		q.Where(admin.StatusEQ(*status))
	}
	total, err := q.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := q.Order(ent.Desc(admin.FieldID)).Offset(page.Offset()).Limit(page.PageSize).WithGroups().All(ctx)
	return items, total, err
}

// Create 创建管理员并写入管理员组关联，root 标识仅供受控初始化使用。
func (p *AdminProvider) Create(ctx context.Context, input AdminInput, root bool) (*ent.Admin, error) {
	now := time.Now()
	create := p.data.client.Admin.Create().SetUsername(input.Username).SetDisplayName(input.DisplayName).SetPasswordHash(input.PasswordHash).SetStatus(input.Status).SetIsRoot(root).SetPasswordChangedAt(now)
	if len(input.GroupIDs) > 0 {
		create.AddGroupIDs(input.GroupIDs...)
	}
	created, err := create.Save(ctx)
	if err != nil {
		return nil, err
	}
	return p.Get(ctx, created.ID)
}

// Update 更新管理员资料与组关联，不处理 root 保护等业务规则。
func (p *AdminProvider) Update(ctx context.Context, id int, input AdminInput) (*ent.Admin, error) {
	update := p.data.client.Admin.UpdateOneID(id).SetDisplayName(input.DisplayName).SetStatus(input.Status).ClearGroups()
	if len(input.GroupIDs) > 0 {
		update.AddGroupIDs(input.GroupIDs...)
	}
	updated, err := update.Save(ctx)
	if err != nil {
		return nil, err
	}
	return p.Get(ctx, updated.ID)
}

// ResetPassword 持久化已哈希的密码、记录改密时间并提升令牌版本使旧会话失效。
func (p *AdminProvider) ResetPassword(ctx context.Context, id int, hash string) error {
	return p.data.client.Admin.UpdateOneID(id).SetPasswordHash(hash).SetPasswordChangedAt(time.Now()).AddTokenVersion(1).Exec(ctx)
}

// UpdateTOTP 持久化管理员的 TOTP 密文与启用状态。
func (p *AdminProvider) UpdateTOTP(ctx context.Context, id int, secretEnc string, enabled bool) error {
	return p.data.client.Admin.UpdateOneID(id).SetTotpSecretEnc(secretEnc).SetTotpEnabled(enabled).Exec(ctx)
}

// ClearTOTP 关闭并清空管理员的 TOTP 密钥，同时提升令牌版本使既有会话重新认证。
func (p *AdminProvider) ClearTOTP(ctx context.Context, id int) error {
	return p.data.client.Admin.UpdateOneID(id).SetTotpSecretEnc("").SetTotpEnabled(false).AddTokenVersion(1).Exec(ctx)
}

// SoftDelete 逻辑删除管理员并提升令牌版本使会话失效。
func (p *AdminProvider) SoftDelete(ctx context.Context, id int) error {
	return p.data.client.Admin.UpdateOneID(id).SetStatus(sharedmodel.AdminStatusDeleted).SetDeletedAt(time.Now()).AddTokenVersion(1).Exec(ctx)
}
