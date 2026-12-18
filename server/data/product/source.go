package product

import (
	"context"
	"regexp"
	"strings"

	"entgo.io/ent/dialect/sql"
	"project.com/data/product/ent"
	"project.com/data/product/ent/source"
	sharedmodel "project.com/model"
)

// DefaultSourceName 标识每个产品子库内置且不可删除的默认兜底推广渠道名称，复用共享 model 真相源。
const DefaultSourceName = sharedmodel.DefaultSourceName

var sourceNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,40}$`)

// IsValidSourceName 校验推广渠道名称是否符合 1~40 位字母、数字、下划线或短横线规则。
func IsValidSourceName(name string) bool {
	return sourceNamePattern.MatchString(name)
}

// SourceProvider 封装单个产品子库 sources 表的查询、后台新增、默认渠道初始化与删除能力。
type SourceProvider struct {
	client *ent.Client
}

// EnsureDefault 幂等确保当前产品子库中存在名称为 default 的默认推广渠道并返回其记录。
func (p *SourceProvider) EnsureDefault(ctx context.Context) (*ent.Source, error) {
	if err := p.client.Source.Create().
		SetName(DefaultSourceName).
		OnConflictColumns(source.FieldName).
		Ignore().
		Exec(ctx); err != nil {
		return nil, err
	}
	return p.GetByName(ctx, DefaultSourceName)
}

// List 按可选关键词分页查询当前产品子库的推广渠道列表。
func (p *SourceProvider) List(ctx context.Context, keyword string, offset, limit int) ([]*ent.Source, int, error) {
	query := p.client.Source.Query()
	trimmed := strings.TrimSpace(keyword)
	if trimmed != "" {
		query = query.Where(source.NameContainsFold(trimmed))
	}
	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	items, err := query.Order(ent.Asc(source.FieldID)).Offset(offset).Limit(limit).All(ctx)
	return items, total, err
}

// ListAllMap 返回当前产品子库全部有效渠道的 name -> id 映射，用于缓存与未知渠道归一。
func (p *SourceProvider) ListAllMap(ctx context.Context) (map[string]int, error) {
	items, err := p.client.Source.Query().Order(ent.Asc(source.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[string]int, len(items))
	for _, item := range items {
		result[item.Name] = item.ID
	}
	return result, nil
}

// GetByID 按主键查询当前产品子库中的推广渠道。
func (p *SourceProvider) GetByID(ctx context.Context, id int) (*ent.Source, error) {
	return p.client.Source.Get(ctx, id)
}

// GetByName 按唯一名称查询当前产品子库中的推广渠道。
func (p *SourceProvider) GetByName(ctx context.Context, name string) (*ent.Source, error) {
	return p.client.Source.Query().Where(source.NameEQ(name)).Only(ctx)
}

// Create 在当前产品子库中新增一条推广渠道记录。
func (p *SourceProvider) Create(ctx context.Context, name string) (*ent.Source, error) {
	return p.client.Source.Create().SetName(name).Save(ctx)
}

// Delete 按主键删除当前产品子库中未被引用的渠道记录。
func (p *SourceProvider) Delete(ctx context.Context, id int) error {
	return p.client.Source.DeleteOneID(id).Exec(ctx)
}

// ListByIDs 按主键集合批量查询渠道名称映射，供统计报表拼装渠道名称使用。
func (p *SourceProvider) ListByIDs(ctx context.Context, ids []int) (map[int]string, error) {
	if len(ids) == 0 {
		return map[int]string{}, nil
	}
	items, err := p.client.Source.Query().Where(source.IDIn(ids...)).All(ctx)
	if err != nil {
		return nil, err
	}
	result := make(map[int]string, len(items))
	for _, item := range items {
		result[item.ID] = item.Name
	}
	return result, nil
}

// ensureDefaultOnClient 在建库迁移阶段直接基于 Ent 客户端幂等初始化 default 默认渠道。
func ensureDefaultOnClient(ctx context.Context, client *ent.Client) error {
	return client.Source.Create().
		SetName(DefaultSourceName).
		OnConflict(sql.ConflictColumns(source.FieldName)).
		Ignore().
		Exec(ctx)
}
