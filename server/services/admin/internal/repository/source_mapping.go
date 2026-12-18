package repository

import (
	productent "project.com/data/product/ent"
	"project.com/services/admin/model"
)

// mapSourceError 将产品子库渠道与事件统计 Ent 错误映射为稳定领域错误。
func mapSourceError(err error) error {
	if err == nil {
		return nil
	}
	if productent.IsNotFound(err) {
		return model.NewError(model.ErrorNotFound, "SOURCE_NOT_FOUND", "推广渠道不存在")
	}
	if productent.IsConstraintError(err) {
		return model.NewError(model.ErrorConflict, "SOURCE_ALREADY_EXISTS", "该推广渠道名称已存在")
	}
	return model.WrapError(model.ErrorInternal, "INTERNAL_ERROR", "服务暂时不可用", err)
}

// collectStatSourceIDs 提取日汇总记录中的去重渠道主键列表用于批量查名。
func collectStatSourceIDs(rows []*productent.SourceDailyStat) []int {
	seen := make(map[int]struct{}, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.SourceID]; !ok {
			seen[row.SourceID] = struct{}{}
			ids = append(ids, row.SourceID)
		}
	}
	return ids
}

// collectLogSourceIDs 提取事件日志记录中的去重渠道主键列表用于批量查名。
func collectLogSourceIDs(rows []*productent.SourceEventLog) []int {
	seen := make(map[int]struct{}, len(rows))
	ids := make([]int, 0, len(rows))
	for _, row := range rows {
		if _, ok := seen[row.SourceID]; !ok {
			seen[row.SourceID] = struct{}{}
			ids = append(ids, row.SourceID)
		}
	}
	return ids
}
