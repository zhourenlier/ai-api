package data

import (
	"context"
	"project.com/data/default/ent"
	"project.com/data/default/ent/admingroup"
)

type AdminGroupProvider struct{ data *Data }

// NewAdminGroupProvider 创建管理员组表的数据访问 Provider。
func NewAdminGroupProvider(data *Data) *AdminGroupProvider { return &AdminGroupProvider{data: data} }

type GroupInput struct {
	Name, Description string
	PermissionIDs     []int
	AllProducts       bool
	ProductIDs        []int
}

type AdminGroupRecord struct {
	Group      *ent.AdminGroup
	AdminCount int
}

// List 查询管理员组、权限、产品范围与聚合管理员数量，不加载全部管理员实体。
func (p *AdminGroupProvider) List(ctx context.Context) ([]AdminGroupRecord, error) {
	groups, err := p.data.client.AdminGroup.Query().Order(ent.Asc(admingroup.FieldName)).WithPermissions().WithProducts().All(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := p.data.AdminGroupCounts(ctx)
	if err != nil {
		return nil, err
	}
	result := make([]AdminGroupRecord, 0, len(groups))
	for _, group := range groups {
		result = append(result, AdminGroupRecord{Group: group, AdminCount: counts[group.ID]})
	}
	return result, nil
}

// Get 按标识查询管理员组及关联数据。
func (p *AdminGroupProvider) Get(ctx context.Context, id int) (*ent.AdminGroup, error) {
	return p.data.client.AdminGroup.Query().Where(admingroup.IDEQ(id)).WithPermissions().WithProducts().WithAdmins().Only(ctx)
}

// FindByIDs 批量查询管理员组，用于一次性校验关联输入。
func (p *AdminGroupProvider) FindByIDs(ctx context.Context, ids []int) ([]*ent.AdminGroup, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return p.data.client.AdminGroup.Query().Where(admingroup.IDIn(ids...)).All(ctx)
}

// FindRoot 查询唯一的受保护 root 管理员组。
func (p *AdminGroupProvider) FindRoot(ctx context.Context) (*ent.AdminGroup, error) {
	return p.data.client.AdminGroup.Query().Where(admingroup.NameEQ("root")).Only(ctx)
}

// Create 创建管理员组，root 标识仅供受控初始化使用；root 组恒定拥有全部产品范围。
func (p *AdminGroupProvider) Create(ctx context.Context, input GroupInput, root bool) (*ent.AdminGroup, error) {
	allProducts := root || input.AllProducts
	create := p.data.client.AdminGroup.Create().
		SetName(input.Name).
		SetDescription(input.Description).
		SetIsRoot(root).
		SetAllProducts(allProducts)
	if len(input.PermissionIDs) > 0 {
		create.AddPermissionIDs(input.PermissionIDs...)
	}
	if !allProducts && len(input.ProductIDs) > 0 {
		create.AddProductIDs(input.ProductIDs...)
	}
	created, err := create.Save(ctx)
	if err != nil {
		return nil, err
	}
	return p.Get(ctx, created.ID)
}

// Update 更新管理员组资料与产品数据范围，root 参数维持受控初始化语义。
func (p *AdminGroupProvider) Update(ctx context.Context, id int, input GroupInput, root bool) (*ent.AdminGroup, error) {
	allProducts := root || input.AllProducts
	update := p.data.client.AdminGroup.UpdateOneID(id).
		SetName(input.Name).
		SetDescription(input.Description).
		SetIsRoot(root).
		SetAllProducts(allProducts).
		ClearPermissions().
		ClearProducts()
	if len(input.PermissionIDs) > 0 {
		update.AddPermissionIDs(input.PermissionIDs...)
	}
	if !allProducts && len(input.ProductIDs) > 0 {
		update.AddProductIDs(input.ProductIDs...)
	}
	if err := update.Exec(ctx); err != nil {
		return nil, err
	}
	return p.Get(ctx, id)
}

// Delete 删除非受保护管理员组，root 保护由业务层先行校验。
func (p *AdminGroupProvider) Delete(ctx context.Context, id int) error {
	return p.data.client.AdminGroup.DeleteOneID(id).Exec(ctx)
}
