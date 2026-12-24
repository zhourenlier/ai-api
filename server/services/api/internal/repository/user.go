package repository

import (
	"context"
	"errors"

	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/services/api/model"
)

// UserRepository 定义用户端按整数产品 ID 访问对应产品子库 users 表的仓储接口。
type UserRepository interface {
	Create(ctx context.Context, productID int, username, nickname, passwordHash string) (model.User, error)
	CreateByPhone(ctx context.Context, productID int, username, nickname, phone string) (model.User, error)
	CreateByEmail(ctx context.Context, productID int, username, nickname, email string) (model.User, error)
	GetByID(ctx context.Context, productID, userID int) (model.User, error)
	GetByPhone(ctx context.Context, productID int, phone string) (model.User, error)
	GetByEmail(ctx context.Context, productID int, email string) (model.User, error)
	GetAuthByUsername(ctx context.Context, productID int, username string) (model.UserAuthRecord, error)
	GetAuthByID(ctx context.Context, productID, userID int) (model.UserAuthRecord, error)
	UpdateProfile(ctx context.Context, productID, userID int, input model.UserProfileUpdateInput, opType int) (model.User, error)
	BindEmail(ctx context.Context, productID, userID int, input model.UserEmailBindInput) (model.User, error)
	ChangePassword(ctx context.Context, productID, userID int, passwordHash, excludeSessionID, ip string) error
	Cancel(ctx context.Context, productID, userID int, reason, ip string) error
}

type userRepository struct {
	manager *productdata.ProductDBManager
}

// NewUserRepository 创建经 ProductDBManager 路由的多产品用户仓储。
func NewUserRepository(manager *productdata.ProductDBManager) UserRepository {
	return &userRepository{manager: manager}
}

// Create 在指定产品子库创建新用户记录，唯一约束冲突按字段映射为精确冲突错误码。
func (r *userRepository) Create(ctx context.Context, productID int, username, nickname, passwordHash string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	created, err := db.Users().Create(ctx, productdata.CreateUserInput{
		Username:     username,
		Nickname:     nickname,
		PasswordHash: passwordHash,
		RegisterWay:  sharedmodel.UserRegisterWayPassword,
		Status:       model.UserStatusEnabled,
	})
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(created), nil
}

// CreateByPhone 在指定产品子库创建手机号验证码首次登录自动注册的用户记录（register_way=3，无初始密码）。
func (r *userRepository) CreateByPhone(ctx context.Context, productID int, username, nickname, phone string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	phoneCopy := phone
	created, err := db.Users().Create(ctx, productdata.CreateUserInput{
		Username:    username,
		Nickname:    nickname,
		Phone:       &phoneCopy,
		RegisterWay: sharedmodel.UserRegisterWayPhone,
		Status:      model.UserStatusEnabled,
	})
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(created), nil
}

// CreateByEmail 在指定产品子库创建邮箱验证码首次登录自动注册的用户记录（register_way=5，无初始密码）。
func (r *userRepository) CreateByEmail(ctx context.Context, productID int, username, nickname, email string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	emailCopy := email
	created, err := db.Users().Create(ctx, productdata.CreateUserInput{
		Username:    username,
		Nickname:    nickname,
		Email:       &emailCopy,
		RegisterWay: sharedmodel.UserRegisterWayEmail,
		Status:      model.UserStatusEnabled,
	})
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

// GetByPhone 按整数产品 ID 与手机号查询用户公开信息。
func (r *userRepository) GetByPhone(ctx context.Context, productID int, phone string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	found, err := db.Users().GetByPhone(ctx, phone)
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(found), nil
}

// GetByEmail 按整数产品 ID 与小写邮箱查询用户公开信息。
func (r *userRepository) GetByEmail(ctx context.Context, productID int, email string) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	found, err := db.Users().GetByEmail(ctx, email)
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(found), nil
}

// BindEmail 在单事务内加行锁首次绑定或覆盖换绑用户邮箱，并同事务记录 UserOpBindEmail 操作审计日志。
func (r *userRepository) BindEmail(ctx context.Context, productID, userID int, input model.UserEmailBindInput) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	emailCopy := input.Email
	operatorType := input.OperatorType
	if operatorType <= 0 {
		operatorType = sharedmodel.UserOperatorTypeUser
	}
	updated, err := db.UpdateUserWithLog(ctx, userID, productdata.UpdateUserFields{
		Email:    &emailCopy,
		SetEmail: true,
	}, sharedmodel.UserOpBindEmail, productdata.OperationActor{
		OperatorType: operatorType,
		OperatorID:   userID,
		IP:           input.IP,
		ClientID:     input.ClientID,
	})
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(updated), nil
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

// GetAuthByID 按整数产品 ID 与用户主键查询用户公开信息及密码哈希，供自助改密与注销校验当前密码使用。
func (r *userRepository) GetAuthByID(ctx context.Context, productID, userID int) (model.UserAuthRecord, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.UserAuthRecord{}, err
	}
	found, err := db.Users().GetByID(ctx, userID)
	if err != nil {
		return model.UserAuthRecord{}, mapUserError(err)
	}
	return model.UserAuthRecord{
		User:         toUserModel(found),
		PasswordHash: found.PasswordHash,
	}, nil
}

// UpdateProfile 在单事务内修改已登录用户本人的昵称或头像并写入操作日志。
func (r *userRepository) UpdateProfile(ctx context.Context, productID, userID int, input model.UserProfileUpdateInput, opType int) (model.User, error) {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return model.User{}, err
	}
	opActorType := input.OperatorType
	if opActorType == 0 {
		opActorType = sharedmodel.UserOperatorTypeUser
	}
	updated, err := db.UpdateUserWithLog(ctx, userID, productdata.UpdateUserFields{
		Nickname: input.Nickname,
		Avatar:   input.Avatar,
	}, opType, productdata.OperationActor{
		OperatorType: opActorType,
		OperatorID:   userID,
		IP:           input.IP,
		ClientID:     input.ClientID,
	})
	if err != nil {
		return model.User{}, mapUserError(err)
	}
	return toUserModel(updated), nil
}

// ChangePassword 在单事务内更新用户密码哈希、吊销除当前设备外全部其他会话并写入操作日志。
func (r *userRepository) ChangePassword(ctx context.Context, productID, userID int, passwordHash, excludeSessionID, ip string) error {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return err
	}
	err = db.ResetPasswordWithLog(ctx, userID, productdata.ResetPasswordTxInput{
		PasswordHash:     passwordHash,
		OpType:           sharedmodel.UserOpChangePassword,
		RevokeReason:     sharedmodel.SessionRevokeReasonPasswordChanged,
		ExcludeSessionID: excludeSessionID,
		Actor: productdata.OperationActor{
			OperatorType: sharedmodel.UserOperatorTypeUser,
			OperatorID:   userID,
			IP:           ip,
		},
	})
	return mapUserError(err)
}

// Cancel 在单事务内完成用户自助注销：备份整行快照至操作日志、清空唯一字段并吊销全部在线会话。
func (r *userRepository) Cancel(ctx context.Context, productID, userID int, reason, ip string) error {
	db, err := r.openProductDB(ctx, productID)
	if err != nil {
		return err
	}
	_, err = db.CancelUserWithLog(ctx, userID, reason, sharedmodel.UserOpSelfCancel, productdata.OperationActor{
		OperatorType: sharedmodel.UserOperatorTypeUser,
		OperatorID:   userID,
		IP:           ip,
	})
	return mapUserError(err)
}

// openProductDB 经 ProductDBManager 获取复用的产品子库连接池，并映射连接级领域错误。
func (r *userRepository) openProductDB(ctx context.Context, productID int) (*productdata.ProductData, error) {
	db, err := r.manager.Get(ctx, productID)
	if err != nil {
		return nil, mapProductDBOpenError(err)
	}
	return db, nil
}

// mapUserError 将产品子库 Ent 错误映射为用户领域错误。
func mapUserError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, productdata.ErrUserCancelled) {
		return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
	}
	switch productdata.UniqueConflictField(err) {
	case "username":
		return model.NewError(model.ErrorConflict, "USERNAME_TAKEN", "用户名已被占用")
	case "phone":
		return model.NewError(model.ErrorConflict, "PHONE_TAKEN", "手机号已被绑定")
	case "email":
		return model.NewError(model.ErrorConflict, "EMAIL_TAKEN", "邮箱已被绑定")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "USER_ALREADY_EXISTS", "用户唯一信息冲突")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}

// toUserModel 将产品子库 Ent User 转换为仅含公开与脱敏字段的领域模型。
func toUserModel(item *productent.User) model.User {
	return model.User{
		ID:        item.ID,
		Username:  item.Username,
		Nickname:  item.Nickname,
		Avatar:    item.Avatar,
		Phone:     sharedmodel.MaskPhone(item.Phone),
		Email:     sharedmodel.MaskEmail(item.Email),
		Status:    item.Status,
		CreatedAt: item.CreatedAt,
	}
}
