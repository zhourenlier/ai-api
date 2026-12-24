package product

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/user"
	sharedmodel "project.com/model"
)

// CreateUserInput 封装在产品子库中创建新用户所需的全部字段。
type CreateUserInput struct {
	Username     string
	Nickname     string
	Avatar       string
	Phone        *string
	Email        *string
	PasswordHash string
	RegisterWay  int
	Remark       *string
	Status       int
}

// UserProvider 独占单个产品子库中 users 表的查询与写入操作。
type UserProvider struct{ client *ent.Client }

// Create 在当前产品子库创建新用户记录。
func (p *UserProvider) Create(ctx context.Context, input CreateUserInput) (*ent.User, error) {
	status := input.Status
	if !sharedmodel.IsValidUserManageStatus(status) {
		status = sharedmodel.UserStatusEnabled
	}
	builder := p.client.User.Create().
		SetUsername(input.Username).
		SetNickname(input.Nickname).
		SetAvatar(input.Avatar).
		SetPasswordHash(input.PasswordHash).
		SetRegisterWay(input.RegisterWay).
		SetStatus(status)
	if input.Phone != nil && *input.Phone != "" {
		builder.SetPhone(*input.Phone)
	}
	if input.Email != nil && *input.Email != "" {
		builder.SetEmail(*input.Email)
	}
	if input.Remark != nil && *input.Remark != "" {
		builder.SetRemark(*input.Remark)
	}
	return builder.Save(ctx)
}

// GetByID 按主键查询当前产品子库中的单个用户。
func (p *UserProvider) GetByID(ctx context.Context, id int) (*ent.User, error) {
	return p.client.User.Get(ctx, id)
}

// GetByIDForUpdate 在事务中按主键加 FOR UPDATE 排他锁查询单个用户，防止并发绑定/解绑或注销竞争。
func (p *UserProvider) GetByIDForUpdate(ctx context.Context, id int) (*ent.User, error) {
	return lockUserForUpdate(ctx, p.client, id)
}

// GetByUsername 按唯一用户名查询当前产品子库中的用户。
func (p *UserProvider) GetByUsername(ctx context.Context, username string) (*ent.User, error) {
	return p.client.User.Query().Where(user.UsernameEQ(username)).Only(ctx)
}

// GetByPhone 按唯一手机号查询当前产品子库中的用户。
func (p *UserProvider) GetByPhone(ctx context.Context, phone string) (*ent.User, error) {
	return p.client.User.Query().Where(user.PhoneEQ(phone)).Only(ctx)
}

// GetByEmail 按唯一小写邮箱查询当前产品子库中的用户。
func (p *UserProvider) GetByEmail(ctx context.Context, email string) (*ent.User, error) {
	return p.client.User.Query().Where(user.EmailEQ(email)).Only(ctx)
}

// ListUsersFilter 描述管理端分页查询产品用户列表的过滤条件。
type ListUsersFilter struct {
	ID       *int
	Username string
	Phone    string
	Email    string
	Status   *int
}

// List 按过滤条件分页查询当前产品子库中的用户列表；未指定状态时默认排除已注销用户。
func (p *UserProvider) List(ctx context.Context, filter ListUsersFilter, offset, limit int) ([]*ent.User, int, error) {
	query := p.client.User.Query()
	if filter.ID != nil && *filter.ID > 0 {
		query = query.Where(user.IDEQ(*filter.ID))
	}
	if filter.Username != "" {
		query = query.Where(user.UsernameContains(filter.Username))
	}
	if filter.Phone != "" {
		query = query.Where(user.PhoneEQ(filter.Phone))
	}
	if filter.Email != "" {
		query = query.Where(user.EmailEQ(filter.Email))
	}
	if filter.Status != nil {
		query = query.Where(user.StatusEQ(*filter.Status))
	} else {
		query = query.Where(user.StatusNEQ(sharedmodel.UserStatusCancelled))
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
