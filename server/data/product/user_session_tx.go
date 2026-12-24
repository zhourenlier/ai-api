package product

import (
	"context"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/usersession"
	sharedmodel "project.com/model"
)

var (
	// ErrSessionInvalid 表示会话不存在、已吊销、已过期、设备码不匹配或凭证哈希不匹配。
	ErrSessionInvalid = errors.New("session invalid")
	// ErrRefreshTokenReused 表示检测到超过宽限期的旧刷新凭证重放，已触发安全吊销。
	ErrRefreshTokenReused = errors.New("refresh token reused")
	// ErrSessionUserDisabled 表示会话所属用户已被停用或注销。
	ErrSessionUserDisabled = errors.New("session user disabled")
)

// CreateLoginSessionInput 描述登录事务中创建新会话与执行设备上限挤下线所需的参数。
type CreateLoginSessionInput struct {
	SessionID        string
	UserID           int
	DeviceCode       string
	Os               int
	IP               string
	UserAgent        string
	LoginWay         int
	RefreshHash      string
	RefreshExpiresAt time.Time
	MaxDevices       int
}

// RefreshSessionInput 描述双 Token 主动刷新事务所需的校验与轮换参数。
type RefreshSessionInput struct {
	SessionID      string
	DeviceCode     string
	PresentedHash  string
	NewRefreshHash string
	RefreshTTL     time.Duration
	RefreshGrace   time.Duration
	SessionMaxLife time.Duration
	Now            time.Time
}

// RefreshSessionResult 返回刷新事务成功后的最新会话、代号与滑动过期时间。
type RefreshSessionResult struct {
	Session *ent.UserSession
	UserID  int
	Gen     int
}

// CreateLoginSession 在单事务内锁定用户行、替换同设备旧会话、按上限挤掉最早会话、写入新会话并更新 last_login_at。
func (d *ProductData) CreateLoginSession(ctx context.Context, input CreateLoginSessionInput) (*ent.UserSession, error) {
	now := time.Now()
	maxDevices := input.MaxDevices
	if maxDevices < sharedmodel.MinAuthMaxDevices {
		maxDevices = sharedmodel.DefaultAuthMaxDevices
	}
	var created *ent.UserSession
	err := d.WithTx(ctx, func(tx *ProductData) error {
		current, lockErr := lockUserForUpdate(ctx, tx.client, input.UserID)
		if lockErr != nil {
			return lockErr
		}
		if current.Status == sharedmodel.UserStatusCancelled {
			return ErrUserCancelled
		}
		if current.Status != sharedmodel.UserStatusEnabled {
			return ErrSessionUserDisabled
		}
		if _, err := tx.client.UserSession.Update().
			Where(
				usersession.UserIDEQ(input.UserID),
				usersession.DeviceCodeEQ(input.DeviceCode),
				usersession.RevokedAtIsNil(),
			).
			SetRevokedAt(now).
			SetRevokeReason(sharedmodel.SessionRevokeReasonSameDeviceRelogin).
			Save(ctx); err != nil {
			return err
		}
		active, err := tx.client.UserSession.Query().
			Where(
				usersession.UserIDEQ(input.UserID),
				usersession.RevokedAtIsNil(),
				usersession.RefreshExpiresAtGT(now),
			).
			Order(usersession.ByCreatedAt(sql.OrderAsc())).
			All(ctx)
		if err != nil {
			return err
		}
		if overflow := len(active) - (maxDevices - 1); overflow > 0 {
			kickIDs := make([]string, 0, overflow)
			for i := 0; i < overflow; i++ {
				kickIDs = append(kickIDs, active[i].ID)
			}
			if _, err := tx.client.UserSession.Update().
				Where(usersession.IDIn(kickIDs...)).
				SetRevokedAt(now).
				SetRevokeReason(sharedmodel.SessionRevokeReasonKicked).
				Save(ctx); err != nil {
				return err
			}
		}
		builder := tx.client.UserSession.Create().
			SetID(input.SessionID).
			SetUserID(input.UserID).
			SetDeviceCode(input.DeviceCode).
			SetOs(input.Os).
			SetUserAgent(truncateString(input.UserAgent, 512)).
			SetLoginWay(input.LoginWay).
			SetTokenGen(1).
			SetRefreshHash(input.RefreshHash).
			SetRefreshExpiresAt(input.RefreshExpiresAt)
		if ip := strings.TrimSpace(input.IP); ip != "" {
			builder.SetIP(ip)
		}
		saved, saveErr := builder.Save(ctx)
		if saveErr != nil {
			return saveErr
		}
		if err := tx.client.User.UpdateOneID(input.UserID).SetLastLoginAt(now).Exec(ctx); err != nil {
			return err
		}
		created = saved
		return nil
	})
	return created, err
}

// RefreshSession 在单事务内锁定会话行，完成设备校验、正常轮换、宽限期内幂等重试或过期重放吊销。
func (d *ProductData) RefreshSession(ctx context.Context, input RefreshSessionInput) (RefreshSessionResult, error) {
	now := input.Now
	if now.IsZero() {
		now = time.Now()
	}
	var result RefreshSessionResult
	var reusedDetected bool
	err := d.WithTx(ctx, func(tx *ProductData) error {
		sess, err := tx.client.UserSession.Query().
			Where(usersession.IDEQ(input.SessionID), func(s *sql.Selector) {
				s.ForUpdate()
			}).
			Only(ctx)
		if err != nil {
			if ent.IsNotFound(err) {
				return ErrSessionInvalid
			}
			return err
		}
		if err := validateSessionRefreshable(sess, input, now); err != nil {
			return err
		}
		u, err := tx.client.User.Get(ctx, sess.UserID)
		if err != nil {
			return ErrSessionInvalid
		}
		if u.Status != sharedmodel.UserStatusEnabled {
			return ErrSessionUserDisabled
		}
		if subtleHashEqual(sess.RefreshHash, input.PresentedHash) {
			nextGen := sess.TokenGen + 1
			saved, saveErr := tx.client.UserSession.UpdateOneID(sess.ID).
				SetTokenGen(nextGen).
				SetPrevRefreshHash(sess.RefreshHash).
				SetPrevValidUntil(now.Add(input.RefreshGrace)).
				SetRefreshHash(input.NewRefreshHash).
				SetRefreshExpiresAt(now.Add(input.RefreshTTL)).
				SetLastRefreshedAt(now).
				Save(ctx)
			if saveErr != nil {
				return saveErr
			}
			result = RefreshSessionResult{Session: saved, UserID: sess.UserID, Gen: nextGen}
			return nil
		}
		if sess.PrevRefreshHash != nil && subtleHashEqual(*sess.PrevRefreshHash, input.PresentedHash) {
			if sess.PrevValidUntil != nil && now.Before(*sess.PrevValidUntil) {
				saved, saveErr := tx.client.UserSession.UpdateOneID(sess.ID).
					SetPrevRefreshHash(sess.RefreshHash).
					SetRefreshHash(input.NewRefreshHash).
					SetRefreshExpiresAt(now.Add(input.RefreshTTL)).
					SetLastRefreshedAt(now).
					Save(ctx)
				if saveErr != nil {
					return saveErr
				}
				result = RefreshSessionResult{Session: saved, UserID: sess.UserID, Gen: saved.TokenGen}
				return nil
			}
			if _, revErr := tx.client.UserSession.UpdateOneID(sess.ID).
				SetRevokedAt(now).
				SetRevokeReason(sharedmodel.SessionRevokeReasonRefreshReused).
				Save(ctx); revErr != nil {
				return revErr
			}
			reusedDetected = true
			result.UserID = sess.UserID
			return nil
		}
		return ErrSessionInvalid
	})
	if err != nil {
		return RefreshSessionResult{}, err
	}
	if reusedDetected {
		return result, ErrRefreshTokenReused
	}
	return result, nil
}

// RevokeUserSession 吊销指定用户的单个会话（如主动退出登录）。
func (d *ProductData) RevokeUserSession(ctx context.Context, userID int, sessionID string, reason int) error {
	return revokeUserSessionsOnClient(ctx, d.client, userID, sessionID, "", reason)
}

// AdminRevokeSessionsWithLog 在单事务内强制下线指定用户的单个或全部在线会话，并写入用户操作日志。
func (d *ProductData) AdminRevokeSessionsWithLog(ctx context.Context, userID int, sessionID string, actor OperationActor) error {
	return d.WithTx(ctx, func(tx *ProductData) error {
		if _, err := tx.client.User.Get(ctx, userID); err != nil {
			return err
		}
		if err := revokeUserSessionsOnClient(ctx, tx.client, userID, sessionID, "", sharedmodel.SessionRevokeReasonAdminKicked); err != nil {
			return err
		}
		scope := "all"
		if sessionID != "" {
			scope = sessionID
		}
		_, err := tx.UserOperationLogs().Create(ctx, CreateUserOperationLogInput{
			UserID:       userID,
			Type:         sharedmodel.UserOpAdminKickSession,
			OperatorType: actor.OperatorType,
			OperatorID:   actor.OperatorID,
			Params:       map[string]any{"session_scope": scope},
			IP:           actor.IP,
		})
		return err
	})
}

// validateSessionRefreshable 检查会话是否未吊销、未过期、设备一致且未超过会话最长寿命。
func validateSessionRefreshable(sess *ent.UserSession, input RefreshSessionInput, now time.Time) error {
	if sess.RevokedAt != nil || !sess.RefreshExpiresAt.After(now) {
		return ErrSessionInvalid
	}
	if sess.DeviceCode != input.DeviceCode {
		return ErrSessionInvalid
	}
	if input.SessionMaxLife > 0 && now.Sub(sess.CreatedAt) > input.SessionMaxLife {
		return ErrSessionInvalid
	}
	return nil
}

// subtleHashEqual 使用常量时间比较两个十六进制哈希字符串，防止计时侧信道攻击。
func subtleHashEqual(a, b string) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

// truncateString 将字符串按字节长度安全截断到指定上限。
func truncateString(value string, maxLen int) string {
	trimmed := strings.TrimSpace(value)
	if len(trimmed) <= maxLen {
		return trimmed
	}
	return trimmed[:maxLen]
}
