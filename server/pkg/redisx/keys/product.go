// Package keys 集中管理全系统 Redis 缓存与分布式锁的逻辑 Key 构造器，按业务域分文件维护。
package keys

import "fmt"

// ProductByKey 返回按 X-Product-Key 缓存产品元数据的逻辑 Key。
func ProductByKey(productKey string) string {
	return fmt.Sprintf("product:key:%s", productKey)
}

// ProductByID 返回按整数 productID 缓存产品元数据的逻辑 Key。
func ProductByID(productID int) string {
	return fmt.Sprintf("product:id:%d", productID)
}

// LockProductCreate 返回创建产品防重分布式锁的逻辑 Key。
func LockProductCreate(productKey string) string {
	return fmt.Sprintf("lock:product:create:%s", productKey)
}

// LockProductProvisionTrigger 返回管理端手动触发重新建库防重分布式锁的逻辑 Key。
func LockProductProvisionTrigger(productID int) string {
	return fmt.Sprintf("lock:product:provision:%d", productID)
}

// LockProductWorkerProvision 返回 Worker 异步建库分布式锁的逻辑 Key。
func LockProductWorkerProvision(productKey string) string {
	return fmt.Sprintf("lock:worker:provision:%s", productKey)
}
