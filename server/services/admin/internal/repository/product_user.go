package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// ProductUserRepository 定义管理端按整数产品 ID 访问对应产品子库用户、日志与会话的仓储接口。
type ProductUserRepository interface {
	List(ctx context.Context, productID int, filter model.ProductUserListFilter, page model.Page) ([]model.ProductUser, int, error)
	GetByID(ctx context.Context, productID, userID int) (model.ProductUser, error)
	Create(ctx context.Context, productID int, input model.ProductUserCreateInput, passwordHash string, actor model.ProductUserActor) (model.ProductUser, error)
	Update(ctx context.Context, productID, userID int, input model.ProductUserUpdateInput, opType int, actor model.ProductUserActor) (model.ProductUser, error)
	ResetPassword(ctx context.Context, productID, userID int, passwordHash string, actor model.ProductUserActor) error
	Cancel(ctx context.Context, productID, userID int, reason string, actor model.ProductUserActor) (model.ProductUser, error)
	ListOperationLogs(ctx context.Context, productID, userID, cursorID, limit int) (model.ProductUserOperationLogPage, error)
	ListSessions(ctx context.Context, productID, userID int, activeOnly bool, page model.Page) ([]model.ProductUserSession, int, error)
	RevokeSessions(ctx context.Context, productID, userID int, sessionID string, actor model.ProductUserActor) error
}

type productUserRepository struct {
	manager *productdata.ProductDBManager
	admins  *defaultdata.AdminProvider
}

// NewProductUserRepository 创建经 ProductDBManager 路由的多产品用户仓储，并注入主库管理员 Provider 用于日志操作人名称补齐。
func NewProductUserRepository(manager *productdata.ProductDBManager, admins *defaultdata.AdminProvider) ProductUserRepository {
	return &productUserRepository{manager: manager, admins: admins}
}

// List 查询指定产品子库中的用户分页列表。
func (r *productUserRepository) List(ctx context.Context, productID int, filter model.ProductUserListFilter, page model.Page) ([]model.ProductUser, int, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := db.Users().List(ctx, productdata.ListUsersFilter{
		ID:       filter.ID,
		Username: filter.Username,
		Phone:    filter.Phone,
		Email:    filter.Email,
		Status:   filter.Status,
	}, page.Offset(), page.PageSize)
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
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	item, err := db.Users().GetByID(ctx, userID)
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// Create 在指定产品子库单事务创建用户并写入操作日志。
func (r *productUserRepository) Create(ctx context.Context, productID int, input model.ProductUserCreateInput, passwordHash string, actor model.ProductUserActor) (model.ProductUser, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	item, err := db.CreateUserWithLog(ctx, productdata.CreateUserInput{
		Username:     input.Username,
		Nickname:     input.Nickname,
		Avatar:       input.Avatar,
		Phone:        input.Phone,
		Email:        input.Email,
		PasswordHash: passwordHash,
		RegisterWay:  sharedmodel.UserRegisterWayAdmin,
		Remark:       input.Remark,
		Status:       input.Status,
	}, toAdminOpActor(actor))
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// Update 在指定产品子库单事务修改用户资料与状态并写入差异日志（停用时同步吊销在线会话）。
func (r *productUserRepository) Update(
	ctx context.Context,
	productID, userID int,
	input model.ProductUserUpdateInput,
	opType int,
	actor model.ProductUserActor,
) (model.ProductUser, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	fields := productdata.UpdateUserFields{
		Nickname:  &input.Nickname,
		Avatar:    input.Avatar,
		Phone:     input.Phone,
		SetPhone:  input.SetPhone,
		Email:     input.Email,
		SetEmail:  input.SetEmail,
		Remark:    input.Remark,
		SetRemark: input.SetRemark,
		Status:    &input.Status,
	}
	item, err := db.UpdateUserWithLog(ctx, userID, fields, opType, toAdminOpActor(actor))
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// ResetPassword 在指定产品子库单事务重置用户密码、吊销全部在线会话并写入操作日志。
func (r *productUserRepository) ResetPassword(ctx context.Context, productID, userID int, passwordHash string, actor model.ProductUserActor) error {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return err
	}
	err = db.ResetPasswordWithLog(ctx, userID, productdata.ResetPasswordTxInput{
		PasswordHash: passwordHash,
		OpType:       sharedmodel.UserOpAdminResetPassword,
		RevokeReason: sharedmodel.SessionRevokeReasonAdminResetPassword,
		Actor:        toAdminOpActor(actor),
	})
	return mapProductUserError(err)
}

// Cancel 在指定产品子库单事务注销用户、写入完整备份日志、清空唯一字段并吊销全部会话。
func (r *productUserRepository) Cancel(ctx context.Context, productID, userID int, reason string, actor model.ProductUserActor) (model.ProductUser, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductUser{}, err
	}
	item, err := db.CancelUserWithLog(ctx, userID, reason, sharedmodel.UserOpAdminCancel, toAdminOpActor(actor))
	if err != nil {
		return model.ProductUser{}, mapProductUserError(err)
	}
	return toProductUserModel(item), nil
}

// ListOperationLogs 按游标分页查询指定用户的操作与注销备份日志，并批量补齐管理员操作人名称。
func (r *productUserRepository) ListOperationLogs(ctx context.Context, productID, userID, cursorID, limit int) (model.ProductUserOperationLogPage, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return model.ProductUserOperationLogPage{}, err
	}
	items, nextCursor, hasMore, err := db.UserOperationLogs().ListByUser(ctx, userID, cursorID, limit)
	if err != nil {
		return model.ProductUserOperationLogPage{}, mapProductUserError(err)
	}
	adminIDs := collectAdminOperatorIDs(items)
	adminNames := map[int]string{}
	if r.admins != nil && len(adminIDs) > 0 {
		if loaded, nameErr := r.admins.FindNamesByIDs(ctx, adminIDs); nameErr == nil {
			adminNames = loaded
		}
	}
	result := make([]model.ProductUserOperationLog, 0, len(items))
	for _, item := range items {
		result = append(result, model.ProductUserOperationLog{
			ID:           item.ID,
			UserID:       item.UserID,
			Type:         item.Type,
			OperatorType: item.OperatorType,
			OperatorID:   item.OperatorID,
			OperatorName: resolveUserOperatorName(item.OperatorType, item.OperatorID, item.Params, adminNames),
			Params:       item.Params,
			IP:           item.IP,
			CreatedAt:    item.CreatedAt,
		})
	}
	return model.ProductUserOperationLogPage{
		Items:      result,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// ListSessions 分页查询指定用户的在线设备或全部登录会话记录。
func (r *productUserRepository) ListSessions(ctx context.Context, productID, userID int, activeOnly bool, page model.Page) ([]model.ProductUserSession, int, error) {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return nil, 0, err
	}
	items, total, err := db.UserSessions().ListByUser(ctx, userID, activeOnly, page.Offset(), page.PageSize)
	if err != nil {
		return nil, 0, mapProductUserError(err)
	}
	now := time.Now()
	result := make([]model.ProductUserSession, 0, len(items))
	for _, item := range items {
		result = append(result, model.ProductUserSession{
			ID:               item.ID,
			UserID:           item.UserID,
			DeviceCode:       item.DeviceCode,
			Os:               item.Os,
			IP:               item.IP,
			UserAgent:        item.UserAgent,
			LoginWay:         item.LoginWay,
			TokenGen:         item.TokenGen,
			Active:           item.RevokedAt == nil && item.RefreshExpiresAt.After(now),
			RefreshExpiresAt: item.RefreshExpiresAt,
			LastRefreshedAt:  item.LastRefreshedAt,
			CreatedAt:        item.CreatedAt,
			RevokedAt:        item.RevokedAt,
			RevokeReason:     item.RevokeReason,
		})
	}
	return result, total, nil
}

// RevokeSessions 强制下线指定用户的单个或全部在线会话并写入操作日志。
func (r *productUserRepository) RevokeSessions(ctx context.Context, productID, userID int, sessionID string, actor model.ProductUserActor) error {
	db, err := openManagedProductDB(ctx, r.manager, productID)
	if err != nil {
		return err
	}
	return mapProductUserError(db.AdminRevokeSessionsWithLog(ctx, userID, sessionID, toAdminOpActor(actor)))
}

// resolveUserOperatorName 按操作人类型解析展示名，区分用户本人、平台管理员与内部子系统调用方。
func resolveUserOperatorName(operatorType, operatorID int, params map[string]any, adminNames map[int]string) string {
	switch operatorType {
	case sharedmodel.UserOperatorTypeAdmin:
		if name, ok := adminNames[operatorID]; ok && name != "" {
			return name
		}
		return "管理员"
	case sharedmodel.UserOperatorTypeInternal:
		if raw, ok := params["client_id"].(string); ok && strings.TrimSpace(raw) != "" {
			return fmt.Sprintf("内部系统(%s)", strings.TrimSpace(raw))
		}
		return "内部系统"
	default:
		return "用户本人"
	}
}

// toAdminOpActor 将管理端操作人上下文转换为产品库事务写入器所需的 OperationActor。
func toAdminOpActor(actor model.ProductUserActor) productdata.OperationActor {
	return productdata.OperationActor{
		OperatorType: sharedmodel.UserOperatorTypeAdmin,
		OperatorID:   actor.AdminID,
		IP:           actor.IP,
	}
}

// collectAdminOperatorIDs 提取日志列表中去重后的管理员操作人主键集合。
func collectAdminOperatorIDs(items []*productent.UserOperationLog) []int {
	seen := make(map[int]struct{})
	ids := make([]int, 0)
	for _, item := range items {
		if item.OperatorType != sharedmodel.UserOperatorTypeAdmin || item.OperatorID <= 0 {
			continue
		}
		if _, ok := seen[item.OperatorID]; ok {
			continue
		}
		seen[item.OperatorID] = struct{}{}
		ids = append(ids, item.OperatorID)
	}
	return ids
}

// mapProductUserError 将产品子库 Ent 与约束错误映射为精确的管理端用户领域错误。
func mapProductUserError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, productdata.ErrUserCancelled) {
		return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该用户已注销，无法继续操作")
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	switch productdata.UniqueConflictField(err) {
	case "username":
		return model.NewError(model.ErrorConflict, "USERNAME_TAKEN", "用户名已被占用")
	case "phone":
		return model.NewError(model.ErrorConflict, "PHONE_TAKEN", "手机号已被其他用户绑定")
	case "email":
		return model.NewError(model.ErrorConflict, "EMAIL_TAKEN", "邮箱已被其他用户绑定")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "USER_ALREADY_EXISTS", "用户唯一信息冲突")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}

// toProductUserModel 将产品子库 Ent User 转换为不含密码哈希的管理端领域模型。
func toProductUserModel(item *productent.User) model.ProductUser {
	return model.ProductUser{
		ID:          item.ID,
		Username:    item.Username,
		Nickname:    item.Nickname,
		Avatar:      item.Avatar,
		Phone:       item.Phone,
		Email:       item.Email,
		RegisterWay: item.RegisterWay,
		Remark:      item.Remark,
		LastLoginAt: item.LastLoginAt,
		Status:      item.Status,
		CancelledAt: item.CancelledAt,
		CreatedAt:   item.CreatedAt,
		UpdatedAt:   item.UpdatedAt,
	}
}
