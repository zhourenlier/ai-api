package data

import (
	"context"

	"entgo.io/ent/dialect/sql"
	"project.com/data/default/ent"
	"project.com/data/default/ent/productoauthapp"
)

// ProductOAuthAppProvider 独占主库 product_oauth_apps 表的产品应用授权查询与事务覆盖写入。
type ProductOAuthAppProvider struct{ data *Data }

// NewProductOAuthAppProvider 创建产品级第三方应用授权表 Provider。
func NewProductOAuthAppProvider(data *Data) *ProductOAuthAppProvider {
	return &ProductOAuthAppProvider{data: data}
}

// ListByProduct 查询指定产品的全部第三方应用选用记录（含启停状态）。
func (p *ProductOAuthAppProvider) ListByProduct(ctx context.Context, productID int) ([]*ent.ProductOAuthApp, error) {
	return p.data.client.ProductOAuthApp.Query().
		Where(productoauthapp.ProductIDEQ(productID)).
		Order(
			productoauthapp.ByProvider(sql.OrderAsc()),
			productoauthapp.ByAppType(sql.OrderAsc()),
			productoauthapp.ByIsDefault(sql.OrderDesc()),
			productoauthapp.ByID(sql.OrderAsc()),
		).
		All(ctx)
}

// ListEnabledByProduct 查询指定产品当前启用的第三方应用选用记录。
func (p *ProductOAuthAppProvider) ListEnabledByProduct(ctx context.Context, productID int) ([]*ent.ProductOAuthApp, error) {
	return p.data.client.ProductOAuthApp.Query().
		Where(
			productoauthapp.ProductIDEQ(productID),
			productoauthapp.EnabledEQ(true),
		).
		Order(
			productoauthapp.ByProvider(sql.OrderAsc()),
			productoauthapp.ByAppType(sql.OrderAsc()),
			productoauthapp.ByIsDefault(sql.OrderDesc()),
			productoauthapp.ByID(sql.OrderAsc()),
		).
		All(ctx)
}

// CountByOAuthAppID 统计指定应用账号正被多少个产品引用，用于删除应用前防呆校验。
func (p *ProductOAuthAppProvider) CountByOAuthAppID(ctx context.Context, oauthAppID int) (int, error) {
	return p.data.client.ProductOAuthApp.Query().
		Where(productoauthapp.OauthAppIDEQ(oauthAppID)).
		Count(ctx)
}

// CountGroupByOAuthAppIDs 单次聚合查询多个应用账号各自被多少个产品引用，避免列表接口产生 N+1 查询。
func (p *ProductOAuthAppProvider) CountGroupByOAuthAppIDs(ctx context.Context, oauthAppIDs []int) (map[int]int, error) {
	result := make(map[int]int, len(oauthAppIDs))
	if len(oauthAppIDs) == 0 {
		return result, nil
	}
	var rows []struct {
		OAuthAppID int `json:"oauth_app_id"`
		Count      int `json:"count"`
	}
	err := p.data.client.ProductOAuthApp.Query().
		Where(productoauthapp.OauthAppIDIn(oauthAppIDs...)).
		GroupBy(productoauthapp.FieldOauthAppID).
		Aggregate(ent.Count()).
		Scan(ctx, &rows)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.OAuthAppID] = row.Count
	}
	return result, nil
}

// ListProductIDsByOAuthAppID 反查所有正在引用指定第三方应用账号的产品 ID 列表，供编辑或停用应用后联动清理缓存。
func (p *ProductOAuthAppProvider) ListProductIDsByOAuthAppID(ctx context.Context, oauthAppID int) ([]int, error) {
	rows, err := p.data.client.ProductOAuthApp.Query().
		Where(productoauthapp.OauthAppIDEQ(oauthAppID)).
		Select(productoauthapp.FieldProductID).
		All(ctx)
	if err != nil {
		return nil, err
	}
	seen := make(map[int]struct{}, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.ProductID]; !ok {
			seen[row.ProductID] = struct{}{}
			ids = append(ids, row.ProductID)
		}
	}
	return ids, nil
}

// ProductOAuthAppBindingInput 描述单条待保存的产品第三方应用选用项。
type ProductOAuthAppBindingInput struct {
	Provider   int
	AppType    int
	OAuthAppID int
	IsDefault  bool
	Enabled    bool
}

// ReplaceForProduct 在单事务内全量覆盖保存指定产品的第三方登录应用选用列表。
func (p *ProductOAuthAppProvider) ReplaceForProduct(
	ctx context.Context,
	productID int,
	updatedBy int,
	items []ProductOAuthAppBindingInput,
) ([]*ent.ProductOAuthApp, error) {
	var saved []*ent.ProductOAuthApp
	err := p.data.WithTx(ctx, func(tx *Data) error {
		if _, delErr := tx.client.ProductOAuthApp.Delete().
			Where(productoauthapp.ProductIDEQ(productID)).
			Exec(ctx); delErr != nil {
			return delErr
		}
		if len(items) == 0 {
			saved = []*ent.ProductOAuthApp{}
			return nil
		}
		builders := make([]*ent.ProductOAuthAppCreate, 0, len(items))
		for _, item := range items {
			builder := tx.client.ProductOAuthApp.Create().
				SetProductID(productID).
				SetProvider(item.Provider).
				SetAppType(item.AppType).
				SetOauthAppID(item.OAuthAppID).
				SetIsDefault(item.IsDefault).
				SetEnabled(item.Enabled)
			if updatedBy > 0 {
				builder.SetUpdatedBy(updatedBy)
			}
			builders = append(builders, builder)
		}
		rows, createErr := tx.client.ProductOAuthApp.CreateBulk(builders...).Save(ctx)
		if createErr != nil {
			return createErr
		}
		saved = rows
		return nil
	})
	return saved, err
}
