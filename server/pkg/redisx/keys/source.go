package keys

import "fmt"

// ProductSources 返回按整数 productID 缓存产品推广渠道白名单映射的逻辑 Key。
func ProductSources(productID int) string {
	return fmt.Sprintf("product:%d:sources:map", productID)
}

// LockSourceCreate 返回产品子库新增渠道防重分布式锁的逻辑 Key。
func LockSourceCreate(productID int, name string) string {
	return fmt.Sprintf("lock:source:create:%d:%s", productID, name)
}
