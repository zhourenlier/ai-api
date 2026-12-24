package repository

import (
	"context"
	"crypto/rand"
	"log/slog"
	"math/big"
	"strings"
	"time"

	defaultdata "project.com/data/default"
	productdata "project.com/data/product"
	productent "project.com/data/product/ent"
	sharedmodel "project.com/model"
	"project.com/pkg/redisx"
	rediskeys "project.com/pkg/redisx/keys"
	"project.com/services/api/model"
)

const oauthUsernameAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// OAuthRepository 定义用户端第三方配置读取、身份归并登录与个人中心绑定解绑的仓储接口。
type OAuthRepository interface {
	ListEnabledProductApps(ctx context.Context, productID int) ([]model.ProductOAuthConfigItem, error)
	FindOrCreateUserByOAuth(ctx context.Context, productID int, input model.OAuthResolveUserInput) (model.User, bool, error)
	BindOAuthToUser(ctx context.Context, productID, userID int, input model.OAuthBindInput) error
	ListUserBindings(ctx context.Context, productID, userID int) ([]model.UserOAuthBindingSummary, error)
	UnbindOAuthFromUser(ctx context.Context, productID, userID, provider int, ip string) error
}

type oauthRepository struct {
	productApps *defaultdata.ProductOAuthAppProvider
	oauthApps   *defaultdata.OAuthAppProvider
	manager     *productdata.ProductDBManager
	cache       *redisx.Cache
}

// NewOAuthRepository 创建用户端第三方登录与绑定仓储。
func NewOAuthRepository(
	productApps *defaultdata.ProductOAuthAppProvider,
	oauthApps *defaultdata.OAuthAppProvider,
	manager *productdata.ProductDBManager,
	cache *redisx.Cache,
) OAuthRepository {
	return &oauthRepository{
		productApps: productApps,
		oauthApps:   oauthApps,
		manager:     manager,
		cache:       cache,
	}
}

// ListEnabledProductApps 读取并缓存指定产品在主库启用的全部第三方登录应用配置，Redis 异常时自动降级回源。
func (r *oauthRepository) ListEnabledProductApps(ctx context.Context, productID int) ([]model.ProductOAuthConfigItem, error) {
	items, found, err := redisx.GetOrLoad(ctx, r.cache, rediskeys.ProductOAuthConfig(productID), redisx.CacheOptions{
		TTL: 5 * time.Minute,
	}, func(loadCtx context.Context) ([]model.ProductOAuthConfigItem, bool, error) {
		loaded, loadErr := r.loadEnabledProductAppsFromMaster(loadCtx, productID)
		if loadErr != nil {
			return nil, false, loadErr
		}
		return loaded, true, nil
	})
	if err != nil {
		return nil, err
	}
	if !found || items == nil {
		return []model.ProductOAuthConfigItem{}, nil
	}
	return items, nil
}

// loadEnabledProductAppsFromMaster 从主库查询产品启用的映射记录并过滤掉全局已停用的应用账号。
func (r *oauthRepository) loadEnabledProductAppsFromMaster(ctx context.Context, productID int) ([]model.ProductOAuthConfigItem, error) {
	bindings, err := r.productApps.ListEnabledByProduct(ctx, productID)
	if err != nil {
		return nil, err
	}
	if len(bindings) == 0 {
		return []model.ProductOAuthConfigItem{}, nil
	}
	appIDs := make([]int, 0, len(bindings))
	for _, b := range bindings {
		appIDs = append(appIDs, b.OauthAppID)
	}
	appMap, err := r.oauthApps.GetByIDs(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	result := make([]model.ProductOAuthConfigItem, 0, len(bindings))
	for _, b := range bindings {
		app, ok := appMap[b.OauthAppID]
		if !ok || app.Status != sharedmodel.OAuthStatusEnabled {
			continue
		}
		subjectID := 0
		if app.SubjectID != nil {
			subjectID = *app.SubjectID
		}
		result = append(result, model.ProductOAuthConfigItem{
			OAuthAppID: app.ID,
			Provider:   app.Provider,
			AppType:    app.AppType,
			SubjectID:  subjectID,
			AppID:      app.AppID,
			Config:     app.Config,
			IsDefault:  b.IsDefault,
		})
	}
	return result, nil
}

// FindOrCreateUserByOAuth 在单产品库事务内执行两级寻址；若遇随机用户名碰撞或并发首登唯一冲突，则在事务外层重建干净事务自动重试自愈（避免 PostgreSQL 25P02 事务中止陷阱）。
func (r *oauthRepository) FindOrCreateUserByOAuth(
	ctx context.Context,
	productID int,
	input model.OAuthResolveUserInput,
) (model.User, bool, error) {
	pd, err := r.manager.Get(ctx, productID)
	if err != nil {
		return model.User{}, false, mapProductDBOpenError(err)
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		resolved, newlyCreated, txErr := r.findOrCreateUserOnceTx(ctx, pd, productID, input)
		if txErr == nil {
			return toUserModel(resolved), newlyCreated, nil
		}
		lastErr = txErr
		conflict := productdata.UniqueConflictField(txErr)
		if conflict == "username" || conflict == "oauth_open_id" {
			continue
		}
		return model.User{}, false, mapUserError(txErr)
	}
	return model.User{}, false, mapUserError(lastErr)
}

// findOrCreateUserOnceTx 在单次干净产品库事务内执行精确 OpenID 寻址与 UnionID 回填、同主体 UnionID 归并或新用户创建。
func (r *oauthRepository) findOrCreateUserOnceTx(
	ctx context.Context,
	pd *productdata.ProductData,
	productID int,
	input model.OAuthResolveUserInput,
) (*productent.User, bool, error) {
	var resolved *productent.User
	var newlyCreated bool
	err := pd.WithTx(ctx, func(tx *productdata.ProductData) error {
		bindings := tx.UserOAuthBindings()
		existing, findErr := bindings.FindByAppOpenID(ctx, input.Provider, input.OAuthAppID, input.OpenID)
		if findErr == nil {
			hadUnion := existing.UnionID != nil && *existing.UnionID != ""
			if _, refreshErr := bindings.BackfillAndRefresh(ctx, existing, input.SubjectID, input.UnionID, input.Nickname); refreshErr != nil {
				return refreshErr
			}
			if !hadUnion && input.UnionID != "" {
				slog.Info("oauth.binding.unionid_backfilled",
					"product_id", productID,
					"user_id", existing.UserID,
					"provider", sharedmodel.OAuthProviderCode(input.Provider),
					"app_type", sharedmodel.OAuthAppTypeCode(input.AppType),
					"oauth_app_id", input.OAuthAppID,
				)
			}
			u, getErr := tx.Users().GetByID(ctx, existing.UserID)
			if getErr != nil {
				return getErr
			}
			resolved = u
			return nil
		}
		if !productent.IsNotFound(findErr) {
			return findErr
		}

		if input.SubjectID > 0 && input.UnionID != "" {
			sibling, unionErr := bindings.FindBySubjectUnionID(ctx, input.Provider, input.SubjectID, input.UnionID)
			if unionErr == nil {
				if _, createBindErr := bindings.Create(ctx, productdata.CreateUserOAuthBindingInput{
					UserID:     sibling.UserID,
					Provider:   input.Provider,
					AppType:    input.AppType,
					SubjectID:  input.SubjectID,
					OAuthAppID: input.OAuthAppID,
					AppID:      input.AppID,
					OpenID:     input.OpenID,
					UnionID:    input.UnionID,
					Nickname:   input.Nickname,
				}); createBindErr != nil {
					return createBindErr
				}
				u, getErr := tx.Users().GetByID(ctx, sibling.UserID)
				if getErr != nil {
					return getErr
				}
				slog.Info("oauth.login.unionid_merged",
					"product_id", productID,
					"user_id", sibling.UserID,
					"provider", sharedmodel.OAuthProviderCode(input.Provider),
					"app_type", sharedmodel.OAuthAppTypeCode(input.AppType),
					"subject_id", input.SubjectID,
					"oauth_app_id", input.OAuthAppID,
				)
				resolved = u
				return nil
			}
			if !productent.IsNotFound(unionErr) {
				return unionErr
			}
		}

		createdUser, createErr := createOAuthUserSingleTx(ctx, tx, input)
		if createErr != nil {
			return createErr
		}
		if _, createBindErr := bindings.Create(ctx, productdata.CreateUserOAuthBindingInput{
			UserID:     createdUser.ID,
			Provider:   input.Provider,
			AppType:    input.AppType,
			SubjectID:  input.SubjectID,
			OAuthAppID: input.OAuthAppID,
			AppID:      input.AppID,
			OpenID:     input.OpenID,
			UnionID:    input.UnionID,
			Nickname:   input.Nickname,
		}); createBindErr != nil {
			return createBindErr
		}
		slog.Info("oauth.login.user_auto_created",
			"product_id", productID,
			"user_id", createdUser.ID,
			"provider", sharedmodel.OAuthProviderCode(input.Provider),
			"app_type", sharedmodel.OAuthAppTypeCode(input.AppType),
			"oauth_app_id", input.OAuthAppID,
		)
		resolved = createdUser
		newlyCreated = true
		return nil
	})
	return resolved, newlyCreated, err
}

// BindOAuthToUser 在单事务内校验绑定归属与同平台冲突后，将第三方身份绑定到指定已登录用户并记录操作日志。
func (r *oauthRepository) BindOAuthToUser(ctx context.Context, productID, userID int, input model.OAuthBindInput) error {
	pd, err := r.manager.Get(ctx, productID)
	if err != nil {
		return mapProductDBOpenError(err)
	}
	err = pd.WithTx(ctx, func(tx *productdata.ProductData) error {
		u, lockErr := lockUserRowForOAuth(ctx, tx, userID)
		if lockErr != nil {
			return lockErr
		}
		if u.Status == sharedmodel.UserStatusCancelled {
			return model.NewError(model.ErrorConflict, "USER_CANCELLED", "该账号已注销")
		}
		if u.Status != sharedmodel.UserStatusEnabled {
			return model.NewError(model.ErrorForbidden, "USER_DISABLED", "该账号已被停用")
		}
		bindings := tx.UserOAuthBindings()
		existing, findErr := bindings.FindByAppOpenID(ctx, input.Provider, input.OAuthAppID, input.OpenID)
		if findErr == nil {
			if existing.UserID != userID {
				return model.NewError(model.ErrorConflict, "OAUTH_ACCOUNT_ALREADY_BOUND", "该第三方账号已绑定其他用户")
			}
			_, refreshErr := bindings.BackfillAndRefresh(ctx, existing, input.SubjectID, input.UnionID, input.Nickname)
			return refreshErr
		}
		if !productent.IsNotFound(findErr) {
			return findErr
		}
		if input.SubjectID > 0 && input.UnionID != "" {
			sibling, unionErr := bindings.FindBySubjectUnionID(ctx, input.Provider, input.SubjectID, input.UnionID)
			if unionErr == nil && sibling.UserID != userID {
				return model.NewError(model.ErrorConflict, "OAUTH_ACCOUNT_ALREADY_BOUND", "该第三方账号已绑定其他用户")
			}
			if unionErr != nil && !productent.IsNotFound(unionErr) {
				return unionErr
			}
		}
		sameProviderRows, listErr := bindings.ListByUserAndProvider(ctx, userID, input.Provider)
		if listErr != nil {
			return listErr
		}
		if hasConflictingProviderBinding(sameProviderRows, input.SubjectID, input.UnionID) {
			return model.NewError(model.ErrorConflict, "OAUTH_PROVIDER_ALREADY_BOUND", "当前账号已绑定该平台的其他身份，请先解绑后再重新绑定")
		}
		if _, createErr := bindings.Create(ctx, productdata.CreateUserOAuthBindingInput{
			UserID:     userID,
			Provider:   input.Provider,
			AppType:    input.AppType,
			SubjectID:  input.SubjectID,
			OAuthAppID: input.OAuthAppID,
			AppID:      input.AppID,
			OpenID:     input.OpenID,
			UnionID:    input.UnionID,
			Nickname:   input.Nickname,
		}); createErr != nil {
			return createErr
		}
		_, logErr := tx.UserOperationLogs().Create(ctx, productdata.CreateUserOperationLogInput{
			UserID:       userID,
			Type:         sharedmodel.UserOpBindOAuth,
			OperatorType: sharedmodel.UserOperatorTypeUser,
			OperatorID:   userID,
			Params: map[string]any{
				"provider":     sharedmodel.OAuthProviderCode(input.Provider),
				"app_type":     sharedmodel.OAuthAppTypeCode(input.AppType),
				"oauth_app_id": input.OAuthAppID,
			},
			IP: input.IP,
		})
		if logErr == nil {
			slog.Info("oauth.binding.bound",
				"product_id", productID,
				"user_id", userID,
				"provider", sharedmodel.OAuthProviderCode(input.Provider),
				"app_type", sharedmodel.OAuthAppTypeCode(input.AppType),
				"oauth_app_id", input.OAuthAppID,
			)
		}
		return logErr
	})
	if err != nil {
		if _, isTyped := model.AsError(err); isTyped {
			return err
		}
		return mapUserError(err)
	}
	return nil
}

// ListUserBindings 查询并按第三方平台聚合展示当前用户的绑定状态与已覆盖终端形态。
func (r *oauthRepository) ListUserBindings(ctx context.Context, productID, userID int) ([]model.UserOAuthBindingSummary, error) {
	pd, err := r.manager.Get(ctx, productID)
	if err != nil {
		return nil, mapProductDBOpenError(err)
	}
	rows, err := pd.UserOAuthBindings().ListByUser(ctx, userID)
	if err != nil {
		return nil, mapProductDBOpenError(err)
	}
	order := make([]int, 0, len(rows))
	grouped := make(map[int]*model.UserOAuthBindingSummary)
	seenTypes := make(map[int]map[string]struct{})
	for _, row := range rows {
		summary, exists := grouped[row.Provider]
		if !exists {
			summary = &model.UserOAuthBindingSummary{
				Provider:      row.Provider,
				ProviderCode:  sharedmodel.OAuthProviderCode(row.Provider),
				ProviderLabel: sharedmodel.OAuthProviderLabel(row.Provider),
				AppTypes:      []string{},
				BoundAt:       row.CreatedAt,
			}
			grouped[row.Provider] = summary
			seenTypes[row.Provider] = make(map[string]struct{})
			order = append(order, row.Provider)
		}
		typeCode := sharedmodel.OAuthAppTypeCode(row.AppType)
		if typeCode != "" {
			if _, ok := seenTypes[row.Provider][typeCode]; !ok {
				seenTypes[row.Provider][typeCode] = struct{}{}
				summary.AppTypes = append(summary.AppTypes, typeCode)
			}
		}
		if row.CreatedAt.Before(summary.BoundAt) {
			summary.BoundAt = row.CreatedAt
		}
	}
	items := make([]model.UserOAuthBindingSummary, 0, len(order))
	for _, p := range order {
		items = append(items, *grouped[p])
	}
	return items, nil
}

// UnbindOAuthFromUser 在单事务内加行锁执行防死号校验后解绑指定平台账号并记录审计日志。
func (r *oauthRepository) UnbindOAuthFromUser(ctx context.Context, productID, userID, provider int, ip string) error {
	pd, err := r.manager.Get(ctx, productID)
	if err != nil {
		return mapProductDBOpenError(err)
	}
	err = pd.WithTx(ctx, func(tx *productdata.ProductData) error {
		u, lockErr := lockUserRowForOAuth(ctx, tx, userID)
		if lockErr != nil {
			return lockErr
		}
		bindings := tx.UserOAuthBindings()
		rows, listErr := bindings.ListByUserAndProvider(ctx, userID, provider)
		if listErr != nil {
			return listErr
		}
		if len(rows) == 0 {
			return model.NewError(model.ErrorNotFound, "OAUTH_BINDING_NOT_FOUND", "当前账号未绑定该第三方平台")
		}
		otherBindings, countErr := bindings.CountOtherProvidersByUser(ctx, userID, provider)
		if countErr != nil {
			return countErr
		}
		hasPassword := strings.TrimSpace(u.PasswordHash) != ""
		hasPhone := u.Phone != nil && strings.TrimSpace(*u.Phone) != ""
		hasEmail := u.Email != nil && strings.TrimSpace(*u.Email) != ""
		if !hasPassword && !hasPhone && !hasEmail && otherBindings == 0 {
			return model.NewError(model.ErrorConflict, "CANNOT_UNBIND_LAST_AUTH", "至少需保留一种有效登录方式（密码、手机号、邮箱或其他第三方平台），无法解绑最后一个登录凭证")
		}
		if _, delErr := bindings.DeleteByUserAndProvider(ctx, userID, provider); delErr != nil {
			return delErr
		}
		_, logErr := tx.UserOperationLogs().Create(ctx, productdata.CreateUserOperationLogInput{
			UserID:       userID,
			Type:         sharedmodel.UserOpUnbindOAuth,
			OperatorType: sharedmodel.UserOperatorTypeUser,
			OperatorID:   userID,
			Params:       map[string]any{"provider": sharedmodel.OAuthProviderCode(provider)},
			IP:           ip,
		})
		if logErr == nil {
			slog.Info("oauth.binding.unbound",
				"product_id", productID,
				"user_id", userID,
				"provider", sharedmodel.OAuthProviderCode(provider),
			)
		}
		return logErr
	})
	if err != nil {
		if _, isTyped := model.AsError(err); isTyped {
			return err
		}
		return mapUserError(err)
	}
	return nil
}

// lockUserRowForOAuth 在当前产品库事务中对目标用户行施加 FOR UPDATE 行锁。
func lockUserRowForOAuth(ctx context.Context, tx *productdata.ProductData, userID int) (*productent.User, error) {
	u, err := tx.Users().GetByIDForUpdate(ctx, userID)
	if err != nil {
		if productent.IsNotFound(err) {
			return nil, model.NewError(model.ErrorNotFound, "USER_NOT_FOUND", "用户不存在")
		}
		return nil, err
	}
	return u, nil
}

// hasConflictingProviderBinding 检查用户在同一平台下是否已绑定了不同自然人身份（不同 UnionID 或独立账号）。
func hasConflictingProviderBinding(existing []*productent.UserOAuthBinding, subjectID int, unionID string) bool {
	if len(existing) == 0 {
		return false
	}
	if subjectID <= 0 || unionID == "" {
		return true
	}
	for _, row := range existing {
		if row.SubjectID != subjectID || row.UnionID == nil || *row.UnionID != unionID {
			return true
		}
	}
	return false
}

// createOAuthUserSingleTx 在单次事务中生成随机占位用户名并插入新用户（冲突重试交由外层新建干净事务处理）。
func createOAuthUserSingleTx(ctx context.Context, tx *productdata.ProductData, input model.OAuthResolveUserInput) (*productent.User, error) {
	nickname := strings.TrimSpace(input.Nickname)
	if nickname == "" {
		nickname = sharedmodel.OAuthProviderLabel(input.Provider) + "用户"
	}
	if len([]rune(nickname)) > 64 {
		nickname = string([]rune(nickname)[:64])
	}
	username, err := generateOAuthUsername()
	if err != nil {
		return nil, err
	}
	return tx.Users().Create(ctx, productdata.CreateUserInput{
		Username:    username,
		Nickname:    nickname,
		Avatar:      "",
		RegisterWay: sharedmodel.OAuthRegisterWay(input.Provider, input.AppType),
		Status:      sharedmodel.UserStatusEnabled,
	})
}

// generateOAuthUsername 生成满足全局用户名规则的随机占位用户名（格式 o_<12位小写字母数字>）。
func generateOAuthUsername() (string, error) {
	buf := make([]byte, 12)
	max := big.NewInt(int64(len(oauthUsernameAlphabet)))
	for i := range buf {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf[i] = oauthUsernameAlphabet[n.Int64()]
	}
	return "o_" + string(buf), nil
}
