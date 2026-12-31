package keys

import "fmt"

// ProductDAU 返回按产品 ID 与业务自然日（YYYY-MM-DD）划分的 Redis HyperLogLog 日活键。
func ProductDAU(productID int, statDate string) string {
	return fmt.Sprintf("dau:%d:%s", productID, statDate)
}
