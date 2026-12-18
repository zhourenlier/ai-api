// Package httpbridge 为 HTTP 服务提供主库产品元数据与单产品维护状态的统一中间件适配器。
package httpbridge

import (
	"context"

	"project.com/data/bridge"
	defaultdata "project.com/data/default"
	"project.com/services/common"
)

// MasterLookupAdapter 将主库产品与维护通知 Provider 适配为 HTTP 中间件与连接池管理器所需的窄接口。
type MasterLookupAdapter struct {
	*bridge.ProductMetaAdapter
	products *defaultdata.ProductProvider
	notices  *defaultdata.MaintenanceNoticeProvider
}

// NewMasterLookupAdapter 创建 HTTP 服务共享的主库元数据与单产品维护通知适配器。
func NewMasterLookupAdapter(products *defaultdata.ProductProvider, notices *defaultdata.MaintenanceNoticeProvider) *MasterLookupAdapter {
	return &MasterLookupAdapter{
		ProductMetaAdapter: bridge.NewProductMetaAdapter(products),
		products:           products,
		notices:            notices,
	}
}

// LookupProductByKey 按 X-Product-Key 查询主库产品信息，供 ResolveProduct 中间件使用。
func (a *MasterLookupAdapter) LookupProductByKey(ctx context.Context, productKey string) (common.ProductContext, error) {
	item, err := a.products.GetByKey(ctx, productKey)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return common.ProductContext{}, common.ErrProductNotFound
		}
		return common.ProductContext{}, err
	}
	return common.ProductContext{
		ID:        item.ID,
		Key:       item.ProductKey,
		DBName:    item.DbName,
		QueueMode: item.QueueMode,
		Status:    item.Status,
	}, nil
}

// LookupActiveMaintenance 按整数 productID 查询该产品当前是否开启维护通知，供 CheckProductMaintenance 中间件使用。
func (a *MasterLookupAdapter) LookupActiveMaintenance(ctx context.Context, productID int) (*common.MaintenanceInfo, error) {
	item, err := a.notices.GetEnabledByProductID(ctx, productID)
	if err != nil {
		if defaultdata.IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return &common.MaintenanceInfo{
		Title:   item.Title,
		Content: item.Content,
		StartAt: item.StartAt,
		EndAt:   item.EndAt,
	}, nil
}
