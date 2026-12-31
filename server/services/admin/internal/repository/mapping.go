package repository

import (
	"sort"

	data "project.com/data/default"
	"project.com/data/default/ent"
	"project.com/services/admin/model"
)

// adminDataInput 将领域写入参数转换为表级 Provider 参数。
func adminDataInput(input model.AdminInput) data.AdminInput {
	return data.AdminInput{Username: input.Username, DisplayName: input.DisplayName, PasswordHash: input.PasswordHash, Status: input.Status, GroupIDs: input.GroupIDs}
}

// adminModel 将 Ent 管理员及已加载关联映射为领域模型。
func adminModel(item *ent.Admin) *model.Admin {
	groups := make([]model.Group, 0, len(item.Edges.Groups))
	for _, group := range item.Edges.Groups {
		groups = append(groups, *groupModel(group, len(group.Edges.Admins)))
	}
	return &model.Admin{
		ID:                item.ID,
		Username:          item.Username,
		DisplayName:       item.DisplayName,
		PasswordHash:      item.PasswordHash,
		Status:            item.Status,
		IsRoot:            item.IsRoot,
		TokenVersion:      item.TokenVersion,
		TOTPSecretEnc:     item.TotpSecretEnc,
		TOTPEnabled:       item.TotpEnabled,
		PasswordChangedAt: item.PasswordChangedAt,
		DeletedAt:         item.DeletedAt,
		CreatedAt:         item.CreatedAt,
		Groups:            groups,
	}
}

// groupModel 将 Ent 管理员组、权限边及授权产品范围映射为领域模型。
func groupModel(item *ent.AdminGroup, adminCount int) *model.Group {
	permissions := make([]string, 0, len(item.Edges.Permissions))
	for _, permission := range item.Edges.Permissions {
		permissions = append(permissions, permission.Code)
	}
	allProducts := item.IsRoot || item.AllProducts
	var productIDs []int
	if !allProducts && len(item.Edges.Products) > 0 {
		productIDs = make([]int, 0, len(item.Edges.Products))
		for _, p := range item.Edges.Products {
			productIDs = append(productIDs, p.ID)
		}
		sort.Ints(productIDs)
	}
	return &model.Group{
		ID:              item.ID,
		Name:            item.Name,
		Description:     item.Description,
		IsRoot:          item.IsRoot,
		AllProducts:     allProducts,
		ProductIDs:      productIDs,
		PermissionCodes: permissions,
		AdminCount:      adminCount,
		CreatedAt:       item.CreatedAt,
	}
}

// operationLogModel 将 Ent 操作日志映射为只读领域模型。
func operationLogModel(item *ent.AdminOperationLog) model.OperationLog {
	return model.OperationLog{ID: item.ID, AdminID: item.AdminID, ActorUsername: item.ActorUsername, PermissionCode: item.PermissionCode, Action: item.Action, TargetType: item.TargetType, TargetID: item.TargetID, RequestID: item.RequestID, IP: item.IP, UserAgent: item.UserAgent, Result: item.Result, ErrorCode: item.ErrorCode, DurationMS: item.DurationMs, ChangeSummary: item.ChangeSummary, CreatedAt: item.CreatedAt}
}

// loginLogModel 将 Ent 登录日志映射为只读领域模型。
func loginLogModel(item *ent.AdminLoginLog) model.LoginLog {
	return model.LoginLog{ID: item.ID, AdminID: item.AdminID, Username: item.Username, Event: item.Event, Result: item.Result, Reason: item.Reason, RequestID: item.RequestID, IP: item.IP, UserAgent: item.UserAgent, CreatedAt: item.CreatedAt}
}

// pageData 将领域分页原样交给数据层执行既有归一化规则。
func pageData(page model.Page) data.Page { return data.Page{Page: page.Page, PageSize: page.PageSize} }

// permissionModel 将 Ent 权限目录映射为领域值，不泄露持久化实体。
func permissionModel(item *ent.Permission) model.Permission {
	return model.Permission{ID: item.ID, Code: item.Code, Name: item.Name, Module: item.Module}
}

// permissionDataInputs 统一转换初始化和同步目录使用的权限输入。
func permissionDataInputs(values []model.PermissionInput) []data.PermissionInput {
	inputs := make([]data.PermissionInput, 0, len(values))
	for _, value := range values {
		inputs = append(inputs, data.PermissionInput{Code: value.Code, Name: value.Name, Module: value.Module})
	}
	return inputs
}
