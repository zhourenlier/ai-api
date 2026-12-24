package product

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/useroauthbinding"
)

// UserOAuthBindingProvider 独占单个产品子库中 user_oauth_bindings 表的查询与写入操作。
type UserOAuthBindingProvider struct{ client *ent.Client }

// CreateUserOAuthBindingInput 描述在产品子库中新增一条用户第三方身份绑定所需的字段。
type CreateUserOAuthBindingInput struct {
	UserID     int
	Provider   int
	AppType    int
	SubjectID  int
	OAuthAppID int
	AppID      string
	OpenID     string
	UnionID    string
	Nickname   string
}

// Create 新增一条用户第三方身份绑定记录。
func (p *UserOAuthBindingProvider) Create(ctx context.Context, input CreateUserOAuthBindingInput) (*ent.UserOAuthBinding, error) {
	builder := p.client.UserOAuthBinding.Create().
		SetUserID(input.UserID).
		SetProvider(input.Provider).
		SetAppType(input.AppType).
		SetSubjectID(input.SubjectID).
		SetOauthAppID(input.OAuthAppID).
		SetAppID(input.AppID).
		SetOpenID(input.OpenID).
		SetNickname(input.Nickname)
	if input.UnionID != "" {
		builder.SetUnionID(input.UnionID)
	}
	return builder.Save(ctx)
}

// FindByAppOpenID 按平台、应用账号 ID 与 OpenID 精确查询绑定记录。
func (p *UserOAuthBindingProvider) FindByAppOpenID(ctx context.Context, provider, oauthAppID int, openID string) (*ent.UserOAuthBinding, error) {
	return p.client.UserOAuthBinding.Query().
		Where(
			useroauthbinding.ProviderEQ(provider),
			useroauthbinding.OauthAppIDEQ(oauthAppID),
			useroauthbinding.OpenIDEQ(openID),
		).
		Only(ctx)
}

// FindBySubjectUnionID 按平台、开放平台主体 ID 与 UnionID 查询同主体下最早绑定的用户记录。
func (p *UserOAuthBindingProvider) FindBySubjectUnionID(ctx context.Context, provider, subjectID int, unionID string) (*ent.UserOAuthBinding, error) {
	return p.client.UserOAuthBinding.Query().
		Where(
			useroauthbinding.ProviderEQ(provider),
			useroauthbinding.SubjectIDEQ(subjectID),
			useroauthbinding.UnionIDEQ(unionID),
		).
		Order(useroauthbinding.ByID(sql.OrderAsc())).
		First(ctx)
}

// ListByUser 查询指定用户全部第三方绑定记录。
func (p *UserOAuthBindingProvider) ListByUser(ctx context.Context, userID int) ([]*ent.UserOAuthBinding, error) {
	return p.client.UserOAuthBinding.Query().
		Where(useroauthbinding.UserIDEQ(userID)).
		Order(useroauthbinding.ByProvider(sql.OrderAsc()), useroauthbinding.ByID(sql.OrderAsc())).
		All(ctx)
}

// ListByUserAndProvider 查询指定用户在单个平台下各终端应用的绑定明细。
func (p *UserOAuthBindingProvider) ListByUserAndProvider(ctx context.Context, userID, provider int) ([]*ent.UserOAuthBinding, error) {
	return p.client.UserOAuthBinding.Query().
		Where(
			useroauthbinding.UserIDEQ(userID),
			useroauthbinding.ProviderEQ(provider),
		).
		Order(useroauthbinding.ByID(sql.OrderAsc())).
		All(ctx)
}

// BackfillAndRefresh 静默刷新已有绑定记录的第三方昵称，并在原 UnionID 为空且本次拿到 UnionID 时自动回填。
func (p *UserOAuthBindingProvider) BackfillAndRefresh(
	ctx context.Context,
	binding *ent.UserOAuthBinding,
	subjectID int,
	unionID string,
	nickname string,
) (*ent.UserOAuthBinding, error) {
	updater := p.client.UserOAuthBinding.UpdateOneID(binding.ID)
	changed := false
	if (binding.UnionID == nil || *binding.UnionID == "") && unionID != "" {
		updater.SetUnionID(unionID)
		changed = true
	}
	if binding.SubjectID == 0 && subjectID > 0 {
		updater.SetSubjectID(subjectID)
		changed = true
	}
	if nickname != "" && nickname != binding.Nickname {
		updater.SetNickname(nickname)
		changed = true
	}
	if !changed {
		return binding, nil
	}
	return updater.Save(ctx)
}

// DeleteByUserAndProvider 删除指定用户在单个平台下的全部终端绑定记录，返回删除条数。
func (p *UserOAuthBindingProvider) DeleteByUserAndProvider(ctx context.Context, userID, provider int) (int, error) {
	return p.client.UserOAuthBinding.Delete().
		Where(
			useroauthbinding.UserIDEQ(userID),
			useroauthbinding.ProviderEQ(provider),
		).
		Exec(ctx)
}

// DeleteAllByUser 删除指定用户的全部第三方绑定记录，供用户注销事务清理唯一键使用。
func (p *UserOAuthBindingProvider) DeleteAllByUser(ctx context.Context, userID int) (int, error) {
	return p.client.UserOAuthBinding.Delete().
		Where(useroauthbinding.UserIDEQ(userID)).
		Exec(ctx)
}

// CountOtherProvidersByUser 统计用户除指定平台外仍保留的其他平台绑定条数，用于解绑防死号保护。
func (p *UserOAuthBindingProvider) CountOtherProvidersByUser(ctx context.Context, userID, excludeProvider int) (int, error) {
	return p.client.UserOAuthBinding.Query().
		Where(
			useroauthbinding.UserIDEQ(userID),
			useroauthbinding.ProviderNEQ(excludeProvider),
		).
		Count(ctx)
}
