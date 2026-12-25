package keys

import "fmt"

// ProductPlanList 返回按整数 productID 与套餐类型缓存 C 端启用套餐列表的逻辑 Key。
func ProductPlanList(productID, planType int) string {
	return fmt.Sprintf("product:%d:plans:list:%d", productID, planType)
}

// ProductPlanDetail 返回按整数 productID 与套餐 ID 缓存 C 端唯一套餐详情的逻辑 Key。
func ProductPlanDetail(productID, planID int) string {
	return fmt.Sprintf("product:%d:plans:detail:%d", productID, planID)
}
