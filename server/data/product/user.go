package product

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/user"
	sharedmodel "project.com/model"
)

// UserProvider 独占单个产品子库中 users 表的查询与写入操作。
type UserProvider struct{ client *ent.Client }

// Create 在当前产品子库创建新用户记录。
func (p *UserProvider) Create(ctx context.Context, username, nickname string, phone *string, passwordHash string, status int) (*ent.User, error) {
	if !sharedmodel.IsValidUserStatus(status) {
		status = sharedmodel.UserStatusEnabled
	}
	builder := p.client.User.Create().
		SetUsername(username).
		SetNickname(nickname).
		SetPasswordHash(passwordHash).
		SetStatus(status)
	if phone != nil && *phone != "" {
		builder.SetPhone(*phone)
	}
	return builder.Save(ctx)
}

// GetByID 按主键查询当前产品子库中的单个用户。
func (p *UserProvider) GetByID(ctx context.Context, id int) (*ent.User, error) {
	return p.client.User.Get(ctx, id)
}

// GetByUsername 按唯一用户名查询当前产品子库中的用户。
func (p *UserProvider) GetByUsername(ctx context.Context, username string) (*ent.User, error) {
	return p.client.User.Query().Where(user.UsernameEQ(username)).Only(ctx)
}

// List 按可选用户名模糊条件与整数状态分页查询当前产品子库中的用户列表。
func (p *UserProvider) List(ctx context.Context, username string, status *int, offset, limit int) ([]*ent.User, int, error) {
	query := p.client.User.Query()
	if username != "" {
		query = query.Where(user.UsernameContains(username))
	}
	if status != nil {
		query = query.Where(user.StatusEQ(*status))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.Order(user.ByID(sql.OrderDesc())).Offset(offset).Limit(limit).All(ctx)
	return items, total, err
}

// Update 更新当前产品子库中指定用户的昵称与启停状态。
func (p *UserProvider) Update(ctx context.Context, id int, nickname string, status int) (*ent.User, error) {
	return p.client.User.UpdateOneID(id).
		SetNickname(nickname).
		SetStatus(status).
		Save(ctx)
}
