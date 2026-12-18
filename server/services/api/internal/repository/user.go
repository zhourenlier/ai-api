package repository

import (
	"context"
	"errors"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	"project.com/services/api/model"
)

// UserRepository 定义用户端按整数产品 ID 访问对应产品子库 users 表的仓储接口。
type UserRepository interface {
	Create(ctx context.Context, productID int, username, nickname string, phone *string, passwordHash string) (model.User, error)
	GetByID(ctx context.Context, productID, userID int) (model.User, error)
	GetAuthByUsername(ctx context.Context, productID int, username string) (model.UserAuthRecord, error)
}

type userRepository struct {
	manager *productdata.ProductDBManager
}

// NewUserRepository 创建经 ProductDBManager 路由的多产品用户仓储。
func NewUserRepository(manager *productdata.ProductDBManager) UserRepository {
	return &userRepository{manager: manager}
}

// Create 在指定产品子库创建新用户记录，用户名或手机号冲突统一映射为 USER_ALREADY_EXISTS。
func (r *userRepository) Create(ctx context.Context, productID int, username, nickname string, phone *string, passwordHash string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	created, err := db.Users().Create(ctx, username, nickname, phone, passwordHash, model.UserStatusEnabled)
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(created), nil
}

// GetByID 按整数产品 ID 与用户 ID 查询用户公开信息。
func (r *userRepository) GetByID(ctx context.Context, productID, userID int) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	found, err := db.Users().GetByID(ctx, userID)
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(found), nil
}

// GetAuthByUsername 按整数产品 ID 与用户名查询用户公开信息及密码哈希，仅供登录校验使用。
func (r *userRepository) GetAuthByUsername(ctx context.Context, productID int, username string) (model.UserAuthRecord, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.UserAuthRecord{}, err
	}
	found, err := db.Users().GetByUsername(ctx, username)
	if err != nil {
		return model.UserAuthRecord{}, mapUserError(err)
	}
	return model.UserAuthRecord{
		User:         toUserModel(found),
		PasswordHash: found.PasswordHash,
	}, nil
}

// openProductDB 经 ProductDBManager 获取复用的产品子库连接池，并映射连接级领域错误。
func (r *userRepository) openProductDB(ctx context.Context, productID int) (*productdata.ProductData, error) {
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

// mapUserError 将产品子库 Ent 错误映射为用户领域错误。
func mapUserError(err error) error {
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

// toUserModel 将产品子库 Ent User 转换为仅含公开字段的领域模型。
func toUserModel(item *productent.User) model.User {
	return model.User{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
	}
}
