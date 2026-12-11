package biz

import (
	"fmt"

	"project.com/services/admin/model"
)

type Page = model.Page
type AdminInput = model.AdminInput
type GroupInput = model.GroupInput
type PermissionInput = model.PermissionInput
type RequestMeta = model.RequestMeta
type Principal = model.Principal

// FormatTargetID 将资源标识转换为审计目标标识。
func FormatTargetID(id int) string { return fmt.Sprintf("%d", id) }
