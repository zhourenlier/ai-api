package keys

import "fmt"

// ProductUser 返回按整数 productID 与 userID 缓存产品 C 端用户公开信息的逻辑 Key。
func ProductUser(productID, userID int) string {
	return fmt.Sprintf("product:%d:user:%d", productID, userID)
}

// LockUserRegister 返回产品子库用户注册防重分布式锁的逻辑 Key。
func LockUserRegister(productID int, username string) string {
	return fmt.Sprintf("lock:user:register:%d:%s", productID, username)
}
