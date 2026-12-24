package storage

import (
	"fmt"

	"project.com/conf"
)

// NewVolcengineTOSStorage 为字节跳动火山引擎 TOS 预留的驱动构造入口，后续引入 ve-tos-golang-sdk/v2 时在此落地。
func NewVolcengineTOSStorage(_ conf.Storage, _ conf.Volcengine, _ string) (Storage, error) {
	return nil, fmt.Errorf("%w: volcengine tos driver is reserved and not yet installed", ErrUnsupportedProvider)
}
