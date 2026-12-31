package repository

import (
	"context"

	data "project.com/data/default"
	"project.com/data/default/operate"
	"project.com/services/admin/model"
)

type AdminGroupRepository interface {
	List(context.Context) ([]model.Group, error)
	Get(context.Context, int) (*model.Group, error)
	GetMany(context.Context, []int) ([]model.Group, error)
	Create(context.Context, model.GroupInput) (*model.Group, error)
	Update(context.Context, int, model.GroupInput) (*model.Group, error)
	Delete(context.Context, int) error
	EnsureRoot(context.Context) (*model.Group, error)
}

type adminGroupRepository struct {
	groups   *data.AdminGroupProvider
	products *data.ProductProvider
	operate  *operate.AdminOperateProvider
}

// NewAdminGroupRepository 创建持久化无关的管理员组仓储。
func NewAdminGroupRepository(groups *data.AdminGroupProvider, products *data.ProductProvider, operateProvider *operate.AdminOperateProvider) AdminGroupRepository {
	return &adminGroupRepository{groups: groups, products: products, operate: operateProvider}
}

// List 查询管理员组、权限和聚合管理员数量。
func (r *adminGroupRepository) List(ctx context.Context) ([]model.Group, error) {
	items, err := r.groups.List(ctx)
	if err != nil {
		return nil, mapInternalError(err)
	}
	result := make([]model.Group, 0, len(items))
	for _, item := range items {
		result = append(result, *groupModel(item.Group, item.AdminCount))
	}
	return result, nil
}

// Get 查询单个管理员组。
func (r *adminGroupRepository) Get(ctx context.Context, id int) (*model.Group, error) {
	item, err := r.groups.Get(ctx, id)
	if err != nil {
		return nil, mapReadError(err)
	}
	return groupModel(item, len(item.Edges.Admins)), nil
}

// GetMany 一次查询并验证管理员组集合。
func (r *adminGroupRepository) GetMany(ctx context.Context, ids []int) ([]model.Group, error) {
	items, err := r.groups.FindByIDs(ctx, ids)
	if err != nil {
		return nil, mapInternalError(err)
	}
	if len(items) != len(uniqueInts(ids)) {
		return nil, model.NewError(model.ErrorInvalid, "INVALID_GROUP_REFERENCE", "管理员组不存在")
	}
	result := make([]model.Group, 0, len(items))
	for _, item := range items {
		result = append(result, *groupModel(item, 0))
	}
	return result, nil
}

// Create 在事务中创建管理员组、权限关联与产品数据范围。
func (r *adminGroupRepository) Create(ctx context.Context, input model.GroupInput) (*model.Group, error) {
	allProducts, productIDs, err := r.resolveProductScope(ctx, input)
	if err != nil {
		return nil, err
	}
	item, err := r.operate.CreateGroup(ctx, data.GroupInput{
		Name:        input.Name,
		Description: input.Description,
		AllProducts: allProducts,
		ProductIDs:  productIDs,
	}, input.PermissionCodes)
	if err != nil {
		return nil, mapGroupWriteError(err)
	}
	return groupModel(item, len(item.Edges.Admins)), nil
}

// Update 在事务中更新管理员组、权限关联与产品数据范围。
func (r *adminGroupRepository) Update(ctx context.Context, id int, input model.GroupInput) (*model.Group, error) {
	allProducts, productIDs, err := r.resolveProductScope(ctx, input)
	if err != nil {
		return nil, err
	}
	item, err := r.operate.UpdateGroup(ctx, id, data.GroupInput{
		Name:        input.Name,
		Description: input.Description,
		AllProducts: allProducts,
		ProductIDs:  productIDs,
	}, input.PermissionCodes)
	if err != nil {
		return nil, mapGroupWriteError(err)
	}
	return groupModel(item, len(item.Edges.Admins)), nil
}

// resolveProductScope 归一化并校验管理员组的产品范围配置（allProducts 缺省为 true，指定模式校验所有产品 ID 存在）。
func (r *adminGroupRepository) resolveProductScope(ctx context.Context, input model.GroupInput) (bool, []int, error) {
	allProducts := input.AllProducts == nil || *input.AllProducts
	if allProducts {
		return true, nil, nil
	}
	dedup := make([]int, 0, len(input.ProductIDs))
	seen := make(map[int]struct{}, len(input.ProductIDs))
	for _, pid := range input.ProductIDs {
		if pid <= 0 {
			return false, nil, model.NewError(model.ErrorInvalid, "INVALID_PRODUCT_SCOPE", "授权产品 ID 必须为正整数")
		}
		if _, exists := seen[pid]; !exists {
			seen[pid] = struct{}{}
			dedup = append(dedup, pid)
		}
	}
	if len(dedup) == 0 {
		return false, nil, nil
	}
	found, err := r.products.FindByIDs(ctx, dedup)
	if err != nil {
		return false, nil, mapInternalError(err)
	}
	if len(found) != len(dedup) {
		return false, nil, model.NewError(model.ErrorInvalid, "INVALID_PRODUCT_SCOPE", "包含不存在的授权产品 ID")
	}
	return false, dedup, nil
}

// Delete 删除非 root 管理员组。
func (r *adminGroupRepository) Delete(ctx context.Context, id int) error {
	return mapMutationError(r.groups.Delete(ctx, id))
}

// EnsureRoot 在事务中确保 root 组存在并拥有完整权限。
func (r *adminGroupRepository) EnsureRoot(ctx context.Context) (*model.Group, error) {
	item, err := r.operate.EnsureRootGroup(ctx)
	if err != nil {
		return nil, mapWriteError(err, "ROOT_GROUP_CONFLICT", "root 管理员组初始化冲突")
	}
	return groupModel(item, len(item.Edges.Admins)), nil
}

// uniqueInts 构造唯一标识集合，用于校验批量关联是否完整。
func uniqueInts(values []int) map[int]struct{} {
	result := make(map[int]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}
