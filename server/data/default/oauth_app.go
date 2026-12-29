package data

import (
	"context"
	"strings"

	"entgo.io/ent/dialect/sql"
	"project.com/data/default/ent"
	"project.com/data/default/ent/oauthapp"
	sharedmodel "project.com/model"
)

// OAuthAppProvider 独占主库 oauth_apps 表的查询与写入操作。
type OAuthAppProvider struct{ data *Data }

// NewOAuthAppProvider 创建第三方应用账号池表 Provider。
func NewOAuthAppProvider(data *Data) *OAuthAppProvider {
	return &OAuthAppProvider{data: data}
}

// ListOAuthAppsFilter 描述按平台、终端形态、主体与状态过滤应用账号池的查询条件。
type ListOAuthAppsFilter struct {
	Provider  *int
	AppType   *int
	SubjectID *int
	Status    *int
	Keyword   string
}

// List 按过滤条件查询第三方应用账号池列表。
func (p *OAuthAppProvider) List(ctx context.Context, filter ListOAuthAppsFilter) ([]*ent.OAuthApp, error) {
	query := p.data.client.OAuthApp.Query()
	if filter.Provider != nil && *filter.Provider > 0 {
		query = query.Where(oauthapp.ProviderEQ(*filter.Provider))
	}
	if filter.AppType != nil && *filter.AppType > 0 {
		query = query.Where(oauthapp.AppTypeEQ(*filter.AppType))
	}
	if filter.SubjectID != nil && *filter.SubjectID > 0 {
		query = query.Where(oauthapp.SubjectIDEQ(*filter.SubjectID))
	}
	if filter.Status != nil {
		query = query.Where(oauthapp.StatusEQ(*filter.Status))
	}
	if filter.Keyword != "" {
		query = query.Where(oauthapp.Or(
			oauthapp.NameContains(filter.Keyword),
			oauthapp.AppIDContains(filter.Keyword),
		))
	}
	return query.Order(
		oauthapp.ByProvider(sql.OrderAsc()),
		oauthapp.ByAppType(sql.OrderAsc()),
		oauthapp.ByID(sql.OrderDesc()),
	).All(ctx)
}

// ListEnabled 查询全部处于启用状态的第三方应用账号，供产品设置下拉选项构建。
func (p *OAuthAppProvider) ListEnabled(ctx context.Context) ([]*ent.OAuthApp, error) {
	return p.data.client.OAuthApp.Query().
		Where(oauthapp.StatusEQ(sharedmodel.OAuthStatusEnabled)).
		Order(
			oauthapp.ByProvider(sql.OrderAsc()),
			oauthapp.ByAppType(sql.OrderAsc()),
			oauthapp.ByID(sql.OrderAsc()),
		).
		All(ctx)
}

// FindEnabledByProviderAndAppID 按平台枚举与 AppID 定向查询启用中的第三方应用账号，避免全表扫描。
func (p *OAuthAppProvider) FindEnabledByProviderAndAppID(ctx context.Context, provider int, appID string) (*ent.OAuthApp, error) {
	return p.data.client.OAuthApp.Query().
		Where(
			oauthapp.StatusEQ(sharedmodel.OAuthStatusEnabled),
			oauthapp.ProviderEQ(provider),
			oauthapp.AppIDEQ(strings.TrimSpace(appID)),
		).
		Order(oauthapp.ByID(sql.OrderAsc())).
		First(ctx)
}

// GetByID 按主键查询单个第三方应用账号。
func (p *OAuthAppProvider) GetByID(ctx context.Context, id int) (*ent.OAuthApp, error) {
	return p.data.client.OAuthApp.Get(ctx, id)
}

// GetByIDs 按主键集合批量查询第三方应用账号，返回按主键索引的映射表。
func (p *OAuthAppProvider) GetByIDs(ctx context.Context, ids []int) (map[int]*ent.OAuthApp, error) {
	result := make(map[int]*ent.OAuthApp, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	items, err := p.data.client.OAuthApp.Query().Where(oauthapp.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		result[item.ID] = item
	}
	return result, nil
}

// CountBySubjectID 统计指定开放平台主体下关联的应用账号数量，用于删除主体前防呆校验。
func (p *OAuthAppProvider) CountBySubjectID(ctx context.Context, subjectID int) (int, error) {
	return p.data.client.OAuthApp.Query().Where(oauthapp.SubjectIDEQ(subjectID)).Count(ctx)
}

// CountGroupBySubjectIDs 单次聚合查询多个主体各自关联的应用数量，避免列表接口产生 N+1 查询。
func (p *OAuthAppProvider) CountGroupBySubjectIDs(ctx context.Context, subjectIDs []int) (map[int]int, error) {
	result := make(map[int]int, len(subjectIDs))
	if len(subjectIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		SubjectID int `json:"subject_id"`
		Count     int `json:"count"`
	}
	err := p.data.client.OAuthApp.Query().
		Where(oauthapp.SubjectIDIn(subjectIDs...)).
		GroupBy(oauthapp.FieldSubjectID).
		Aggregate(ent.Count()).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.SubjectID] = row.Count
	}
	return result, nil
}

// CreateOAuthAppInput 描述新增第三方应用账号所需的完整字段。
type CreateOAuthAppInput struct {
	Provider  int
	AppType   int
	SubjectID *int
	Name      string
	AppID     string
	Config    sharedmodel.OAuthAppConfig
	Status    int
	Remark    string
}

// Create 在应用账号池中新增一条第三方应用配置。
func (p *OAuthAppProvider) Create(ctx context.Context, input CreateOAuthAppInput) (*ent.OAuthApp, error) {
	builder := p.data.client.OAuthApp.Create().
		SetProvider(input.Provider).
		SetAppType(input.AppType).
		SetName(input.Name).
		SetAppID(input.AppID).
		SetConfig(input.Config).
		SetStatus(input.Status).
		SetRemark(input.Remark)
	if input.SubjectID != nil && *input.SubjectID > 0 {
		builder.SetSubjectID(*input.SubjectID)
	}
	return builder.Save(ctx)
}

// UpdateOAuthAppInput 描述编辑第三方应用账号的可选字段。
type UpdateOAuthAppInput struct {
	SubjectID    *int
	ClearSubject bool
	Name         *string
	AppID        *string
	Config       *sharedmodel.OAuthAppConfig
	Status       *int
	Remark       *string
}

// Update 按主键更新第三方应用账号配置。
func (p *OAuthAppProvider) Update(ctx context.Context, id int, input UpdateOAuthAppInput) (*ent.OAuthApp, error) {
	updater := p.data.client.OAuthApp.UpdateOneID(id)
	if input.ClearSubject {
		updater.ClearSubjectID()
	} else if input.SubjectID != nil && *input.SubjectID > 0 {
		updater.SetSubjectID(*input.SubjectID)
	}
	if input.Name != nil {
		updater.SetName(*input.Name)
	}
	if input.AppID != nil {
		updater.SetAppID(*input.AppID)
	}
	if input.Config != nil {
		updater.SetConfig(*input.Config)
	}
	if input.Status != nil {
		updater.SetStatus(*input.Status)
	}
	if input.Remark != nil {
		updater.SetRemark(*input.Remark)
	}
	return updater.Save(ctx)
}

// Delete 按主键删除指定的第三方应用账号。
func (p *OAuthAppProvider) Delete(ctx context.Context, id int) error {
	return p.data.client.OAuthApp.DeleteOneID(id).Exec(ctx)
}
