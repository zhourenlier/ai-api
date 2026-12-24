package data

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"project.com/data/default/ent"
	"project.com/data/default/ent/oauthsubject"
)

// OAuthSubjectProvider 独占主库 oauth_subjects 表的查询与写入操作。
type OAuthSubjectProvider struct{ data *Data }

// NewOAuthSubjectProvider 创建开放平台主体表 Provider。
func NewOAuthSubjectProvider(data *Data) *OAuthSubjectProvider {
	return &OAuthSubjectProvider{data: data}
}

// ListOAuthSubjectsFilter 描述按平台与状态过滤开放平台主体列表的查询条件。
type ListOAuthSubjectsFilter struct {
	Provider *int
	Status   *int
	Keyword  string
}

// List 按过滤条件查询开放平台主体列表。
func (p *OAuthSubjectProvider) List(ctx context.Context, filter ListOAuthSubjectsFilter) ([]*ent.OAuthSubject, error) {
	query := p.data.client.OAuthSubject.Query()
	if filter.Provider != nil && *filter.Provider > 0 {
		query = query.Where(oauthsubject.ProviderEQ(*filter.Provider))
	}
	if filter.Status != nil {
		query = query.Where(oauthsubject.StatusEQ(*filter.Status))
	}
	if filter.Keyword != "" {
		query = query.Where(oauthsubject.NameContains(filter.Keyword))
	}
	return query.Order(oauthsubject.ByProvider(sql.OrderAsc()), oauthsubject.ByID(sql.OrderDesc())).All(ctx)
}

// GetByID 按主键查询单个开放平台主体。
func (p *OAuthSubjectProvider) GetByID(ctx context.Context, id int) (*ent.OAuthSubject, error) {
	return p.data.client.OAuthSubject.Get(ctx, id)
}

// GetByIDs 按主键集合批量查询开放平台主体，返回按主键索引的映射表。
func (p *OAuthSubjectProvider) GetByIDs(ctx context.Context, ids []int) (map[int]*ent.OAuthSubject, error) {
	result := make(map[int]*ent.OAuthSubject, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	items, err := p.data.client.OAuthSubject.Query().Where(oauthsubject.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		result[item.ID] = item
	}
	return result, nil
}

// CreateOAuthSubjectInput 描述创建开放平台主体所需的参数。
type CreateOAuthSubjectInput struct {
	Provider int
	Name     string
	Status   int
	Remark   string
}

// Create 新增一条开放平台主体记录。
func (p *OAuthSubjectProvider) Create(ctx context.Context, input CreateOAuthSubjectInput) (*ent.OAuthSubject, error) {
	return p.data.client.OAuthSubject.Create().
		SetProvider(input.Provider).
		SetName(input.Name).
		SetStatus(input.Status).
		SetRemark(input.Remark).
		Save(ctx)
}

// UpdateOAuthSubjectInput 描述编辑开放平台主体所需的字段。
type UpdateOAuthSubjectInput struct {
	Name   *string
	Status *int
	Remark *string
}

// Update 按主键更新开放平台主体的名称、状态或备注。
func (p *OAuthSubjectProvider) Update(ctx context.Context, id int, input UpdateOAuthSubjectInput) (*ent.OAuthSubject, error) {
	updater := p.data.client.OAuthSubject.UpdateOneID(id)
	if input.Name != nil {
		updater.SetName(*input.Name)
	}
	if input.Status != nil {
		updater.SetStatus(*input.Status)
	}
	if input.Remark != nil {
		updater.SetRemark(*input.Remark)
	}
	return updater.Save(ctx)
}

// Delete 按主键删除指定的开放平台主体。
func (p *OAuthSubjectProvider) Delete(ctx context.Context, id int) error {
	return p.data.client.OAuthSubject.DeleteOneID(id).Exec(ctx)
}
