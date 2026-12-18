package keys

import "fmt"

// ActiveMaintenance 返回按整数 productID 缓存单产品生效维护通知的逻辑 Key。
func ActiveMaintenance(productID int) string {
	return fmt.Sprintf("maintenance:active:%d", productID)
}

// LockMaintenanceProduct 返回单产品维护通知启停互斥分布式锁的逻辑 Key。
func LockMaintenanceProduct(productID int) string {
	return fmt.Sprintf("lock:maintenance:product:%d", productID)
}
