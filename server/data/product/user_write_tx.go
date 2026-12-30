package product

import (
	"context"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/user"
	"project.com/data/product/ent/usersession"
	"project.com/data/product/point"
	sharedmodel "project.com/model"
)

// UpdateUserFields 描述修改用户资料的可选字段集合，仅当对应字段指针非空时才更新。
type UpdateUserFields struct {
	Nickname  *string
	Avatar    *string
	Phone     *string
	SetPhone  bool
	Email     *string
	SetEmail  bool
	Remark    *string
	SetRemark bool
	Status    *int
}

// OperationActor 描述发起用户写操作的主体与来源 IP，用于同事务写入操作日志。
type OperationActor struct {
	OperatorType int
	OperatorID   int
	IP           string
	ClientID     string
}

// CreateUserWithLog 在单事务内创建用户并写入创建操作日志。
func (d *ProductData) CreateUserWithLog(ctx context.Context, input CreateUserInput, actor OperationActor) (*ent.User, error) {
	var created *ent.User
	err := d.WithTx(ctx, func(tx *ProductData) error {
		saved, createErr := tx.Users().Create(ctx, input)
		if createErr != nil {
			return createErr
		}
		params := map[string]any{
			"after": map[string]any{
				"username":     saved.Username,
				"nickname":     saved.Nickname,
				"avatar":       saved.Avatar,
				"phone":        saved.Phone,
				"email":        saved.Email,
				"remark":       saved.Remark,
				"status":       saved.Status,
				"register_way": saved.RegisterWay,
			},
		}
		if _, logErr := tx.UserOperationLogs().Create(ctx, CreateUserOperationLogInput{
			UserID:       saved.ID,
			Type:         sharedmodel.UserOpAdminCreate,
			OperatorType: actor.OperatorType,
			OperatorID:   actor.OperatorID,
			Params:       params,
			IP:           actor.IP,
		}); logErr != nil {
			return logErr
		}
		created = saved
		return nil
	})
	return created, err
}

// UpdateUserWithLog 在单事务内加行锁更新用户资料、计算字段差异并写操作日志；若账号从启用改为停用则同步吊销全部在线会话。
func (d *ProductData) UpdateUserWithLog(ctx context.Context, userID int, fields UpdateUserFields, opType int, actor OperationActor) (*ent.User, error) {
	var updated *ent.User
	err := d.WithTx(ctx, func(tx *ProductData) error {
		current, lockErr := lockUserForUpdate(ctx, tx.client, userID)
		if lockErr != nil {
			return lockErr
		}
		if current.Status == sharedmodel.UserStatusCancelled {
			return ErrUserCancelled
		}
		before, after, updater := buildUserDiffAndUpdater(tx.client.User.UpdateOneID(userID), current, fields)
		if len(after) == 0 {
			updated = current
			return nil
		}
		saved, saveErr := updater.Save(ctx)
		if saveErr != nil {
			return saveErr
		}
		if fields.Status != nil && *fields.Status == sharedmodel.UserStatusDisabled && current.Status != sharedmodel.UserStatusDisabled {
			if revokeErr := revokeUserSessionsOnClient(ctx, tx.client, userID, "", "", sharedmodel.SessionRevokeReasonAdminDisabled); revokeErr != nil {
				return revokeErr
			}
		}
		logParams := map[string]any{"before": before, "after": after}
		if cid := strings.TrimSpace(actor.ClientID); cid != "" {
			logParams["client_id"] = cid
		}
		if _, logErr := tx.UserOperationLogs().Create(ctx, CreateUserOperationLogInput{
			UserID:       userID,
			Type:         opType,
			OperatorType: actor.OperatorType,
			OperatorID:   actor.OperatorID,
			Params:       logParams,
			IP:           actor.IP,
		}); logErr != nil {
			return logErr
		}
		updated = saved
		return nil
	})
	return updated, err
}

// ResetPasswordTxInput 描述重置或修改密码事务所需的全部参数。
type ResetPasswordTxInput struct {
	PasswordHash     string
	OpType           int
	RevokeReason     int
	ExcludeSessionID string
	Actor            OperationActor
}

// ResetPasswordWithLog 在单事务内加行锁更新密码哈希、按策略吊销会话并写入操作日志（绝不记录密码或哈希）。
func (d *ProductData) ResetPasswordWithLog(ctx context.Context, userID int, input ResetPasswordTxInput) error {
	return d.WithTx(ctx, func(tx *ProductData) error {
		current, lockErr := lockUserForUpdate(ctx, tx.client, userID)
		if lockErr != nil {
			return lockErr
		}
		if current.Status == sharedmodel.UserStatusCancelled {
			return ErrUserCancelled
		}
		if err := tx.client.User.UpdateOneID(userID).SetPasswordHash(input.PasswordHash).Exec(ctx); err != nil {
			return err
		}
		if err := revokeUserSessionsOnClient(ctx, tx.client, userID, "", input.ExcludeSessionID, input.RevokeReason); err != nil {
			return err
		}
		_, err := tx.UserOperationLogs().Create(ctx, CreateUserOperationLogInput{
			UserID:       userID,
			Type:         input.OpType,
			OperatorType: input.Actor.OperatorType,
			OperatorID:   input.Actor.OperatorID,
			Params:       map[string]any{"sessions_revoked": true},
			IP:           input.Actor.IP,
		})
		return err
	})
}

// CancelUserWithLog 在单事务内加行锁备份用户完整快照到操作日志、清空唯一字段与密码并吊销全部会话。
func (d *ProductData) CancelUserWithLog(ctx context.Context, userID int, reason string, opType int, actor OperationActor) (*ent.User, error) {
	var cancelled *ent.User
	err := d.WithTx(ctx, func(tx *ProductData) error {
		current, lockErr := lockUserForUpdate(ctx, tx.client, userID)
		if lockErr != nil {
			return lockErr
		}
		if current.Status == sharedmodel.UserStatusCancelled {
			return ErrUserCancelled
		}
		now := time.Now()
		bindings, bindErr := tx.UserOAuthBindings().ListByUser(ctx, userID)
		if bindErr != nil {
			return bindErr
		}
		pointsSnap, pointErr := point.SettleUserCancellationTx(ctx, tx.client, point.UserCancelPointsInput{
			UserID:       userID,
			OperatorType: actor.OperatorType,
			OperatorID:   actor.OperatorID,
			Reason:       strings.TrimSpace(reason),
			SQLDB:        tx.sqlDB,
			Now:          now,
		})
		if pointErr != nil {
			return pointErr
		}
		backup := buildUserCancelBackup(current, bindings)
		backup["points_snapshot"] = pointsSnap
		logParams := map[string]any{
			"backup": backup,
			"reason": strings.TrimSpace(reason),
		}
		if _, logErr := tx.UserOperationLogs().Create(ctx, CreateUserOperationLogInput{
			UserID:       userID,
			Type:         opType,
			OperatorType: actor.OperatorType,
			OperatorID:   actor.OperatorID,
			Params:       logParams,
			IP:           actor.IP,
		}); logErr != nil {
			return logErr
		}
		if _, delBindErr := tx.UserOAuthBindings().DeleteAllByUser(ctx, userID); delBindErr != nil {
			return delBindErr
		}
		saved, saveErr := tx.client.User.UpdateOneID(userID).
			SetUsername(sharedmodel.CancelledUsername(userID)).
			SetNickname(sharedmodel.CancelledUserNickname).
			SetAvatar("").
			ClearPhone().
			ClearEmail().
			SetPasswordHash("").
			SetStatus(sharedmodel.UserStatusCancelled).
			SetCancelledAt(now).
			Save(ctx)
		if saveErr != nil {
			return saveErr
		}
		if revokeErr := revokeUserSessionsOnClient(ctx, tx.client, userID, "", "", sharedmodel.SessionRevokeReasonCancelled); revokeErr != nil {
			return revokeErr
		}
		cancelled = saved
		return nil
	})
	return cancelled, err
}

// lockUserForUpdate 在事务中对目标用户行施加 FOR UPDATE 排他锁，防止并发修改或并发注销竞争。
func lockUserForUpdate(ctx context.Context, client *ent.Client, userID int) (*ent.User, error) {
	return client.User.Query().
		Where(user.IDEQ(userID), func(s *sql.Selector) {
			s.ForUpdate()
		}).
		Only(ctx)
}

// buildUserDiffAndUpdater 对比新旧字段值并仅将实际变化的字段追加到 Ent 更新器与日志差异对象。
func buildUserDiffAndUpdater(
	updater *ent.UserUpdateOne,
	current *ent.User,
	fields UpdateUserFields,
) (map[string]any, map[string]any, *ent.UserUpdateOne) {
	before := make(map[string]any)
	after := make(map[string]any)
	if fields.Nickname != nil && *fields.Nickname != current.Nickname {
		before["nickname"] = current.Nickname
		after["nickname"] = *fields.Nickname
		updater.SetNickname(*fields.Nickname)
	}
	if fields.Avatar != nil && *fields.Avatar != current.Avatar {
		before["avatar"] = current.Avatar
		after["avatar"] = *fields.Avatar
		updater.SetAvatar(*fields.Avatar)
	}
	if fields.SetPhone && !equalStringPtr(fields.Phone, current.Phone) {
		before["phone"] = current.Phone
		after["phone"] = fields.Phone
		if fields.Phone == nil || *fields.Phone == "" {
			updater.ClearPhone()
		} else {
			updater.SetPhone(*fields.Phone)
		}
	}
	if fields.SetEmail && !equalStringPtr(fields.Email, current.Email) {
		before["email"] = current.Email
		after["email"] = fields.Email
		if fields.Email == nil || *fields.Email == "" {
			updater.ClearEmail()
		} else {
			updater.SetEmail(*fields.Email)
		}
	}
	if fields.SetRemark && !equalStringPtr(fields.Remark, current.Remark) {
		before["remark"] = current.Remark
		after["remark"] = fields.Remark
		if fields.Remark == nil || *fields.Remark == "" {
			updater.ClearRemark()
		} else {
			updater.SetRemark(*fields.Remark)
		}
	}
	if fields.Status != nil && *fields.Status != current.Status {
		before["status"] = current.Status
		after["status"] = *fields.Status
		updater.SetStatus(*fields.Status)
	}
	return before, after, updater
}

// buildUserCancelBackup 构造注销前用户的完整数据快照与第三方绑定快照（严格排除密码哈希）。
func buildUserCancelBackup(current *ent.User, bindings []*ent.UserOAuthBinding) map[string]any {
	oauthSnapshots := make([]map[string]any, 0, len(bindings))
	for _, b := range bindings {
		oauthSnapshots = append(oauthSnapshots, map[string]any{
			"provider":     b.Provider,
			"app_type":     b.AppType,
			"subject_id":   b.SubjectID,
			"oauth_app_id": b.OauthAppID,
			"app_id":       b.AppID,
			"open_id":      b.OpenID,
			"union_id":     b.UnionID,
			"nickname":     b.Nickname,
		})
	}
	return map[string]any{
		"id":             current.ID,
		"username":       current.Username,
		"nickname":       current.Nickname,
		"avatar":         current.Avatar,
		"phone":          current.Phone,
		"email":          current.Email,
		"register_way":   current.RegisterWay,
		"remark":         current.Remark,
		"status":         current.Status,
		"last_login_at":  current.LastLoginAt,
		"params":         current.Params,
		"oauth_bindings": oauthSnapshots,
		"created_at":     current.CreatedAt,
	}
}

// revokeUserSessionsOnClient 在指定 Ent 客户端/事务上按过滤条件批量吊销用户未吊销的在线会话。
func revokeUserSessionsOnClient(
	ctx context.Context,
	client *ent.Client,
	userID int,
	onlySessionID string,
	excludeSessionID string,
	reason int,
) error {
	now := time.Now()
	updater := client.UserSession.Update().
		Where(
			usersession.UserIDEQ(userID),
			usersession.RevokedAtIsNil(),
		).
		SetRevokedAt(now).
		SetRevokeReason(reason)
	if onlySessionID != "" {
		updater.Where(usersession.IDEQ(onlySessionID))
	}
	if excludeSessionID != "" {
		updater.Where(usersession.IDNEQ(excludeSessionID))
	}
	_, err := updater.Save(ctx)
	return err
}

// equalStringPtr 比较两个可选字符串指针的值是否语义一致（nil 与空串视为等价）。
func equalStringPtr(a, b *string) bool {
	va, vb := "", ""
	if a != nil {
		va = *a
	}
	if b != nil {
		vb = *b
	}
	return va == vb
}
