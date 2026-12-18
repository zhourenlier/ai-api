package repository

import (
	"context"
	"errors"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	"project.com/services/admin/model"
)

// ProductUserRepository 定义管理端按整数产品 ID 访问对应产品子库用户表的仓储接口。
type ProductUserRepository interface {
	List(ctx context.Context, productID int, username string, status *int, page model.Page) ([]model.ProductUser, int, error)
	GetByID(ctx context.Context, productID, userID int) (model.ProductUser, error)
	Update(ctx context.Context, productID, userID int, input model.ProductUserUpdateInput) (model.ProductUser, error)
}

type productUserRepository struct {
	manager *productdata.ProductDBManager
}

// NewProductUserRepository 创建经 ProductDBManager 路由的多产品用户仓储。
func NewProductUserRepository(manager *productdata.ProductDBManager) ProductUserRepository {
	return &productUserRepository{manager: manager}
}

// List 查询指定产品子库中的用户分页列表。
func (r *productUserRepository) List(ctx context.Context, productID int, username string, status *int, page model.Page) ([]model.ProductUser, int, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := db.Users().List(ctx, username, status, page.Offset(), page.PageSize)
	if err != nil {
		return nil, 0, mapProductUserError(err)
	}
	result := make([]model.ProductUser, 0, len(items))
	for _, item := range items {
		result = append(result, toProductUserModel(item))
	}
	return result, total, nil
}

// GetByID 查询指定产品子库中的单个用户详情。
func (r *productUserRepository) GetByID(ctx context.Context, productID, userID int) (model.ProductUser, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	item, err := db.Users().GetByID(ctx, userID)
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// Update 修改指定产品子库中的用户昵称与状态。
func (r *productUserRepository) Update(ctx context.Context, productID, userID int, input model.ProductUserUpdateInput) (model.ProductUser, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	item, err := db.Users().Update(ctx, userID, input.Nickname, input.Status)
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// openProductDB 经 ProductDBManager 获取复用连接池并将连接状态错误映射为领域错误。
func (r *productUserRepository) openProductDB(ctx context.Context, productID int) (*productdata.ProductData, error) {
	db, err := r.manager.Get(ctx, productID)
	if err == nil {
		return db, nil
	}
	switch {
	case errors.Is(err, productdata.ErrProductNotFound):
		return nil, model.NewError(model.ErrorNotFound, "PRODUCT_NOT_FOUND", "指定产品不存在")
	case errors.Is(err, productdata.ErrProductNotReady):
		return nil, model.NewError(model.ErrorForbidden, "PRODUCT_UNAVAILABLE", "指定产品尚未就绪或已停用")
	case errors.Is(err, productdata.ErrProductDBUnavailable):
		return nil, model.WrapError(model.ErrorUnavailable, "PRODUCT_DB_UNAVAILABLE", "目标产品数据库暂不可用", err)
	default:
		return nil, model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
	}
}

// mapProductUserError 将产品子库 Ent 错误映射为稳定的用户领域错误。
func mapProductUserError(err error) error {
	if err == nil {
		return nil
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "USER_ALREADY_EXISTS", "用户名或手机号已存在")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}

// toProductUserModel 将产品子库 Ent User 转换为不含密码哈希的管理端领域模型。
func toProductUserModel(item *productent.User) model.ProductUser {
	return model.ProductUser{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Phone:     item.Phone,
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
		UpdatedAt: item.UpdatedAt,
	}
}
