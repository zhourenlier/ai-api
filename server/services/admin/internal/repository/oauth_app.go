package repository

import (
	"context"

	data "project.com/data/default"
	"project.com/data/default/ent"
	sharedmodel "project.com/model"
	"project.com/services/admin/model"
)

// OAuthAppRepository 封装主库开放平台主体、应用账号池及产品级第三方登录映射的仓储访问。
type OAuthAppRepository struct {
	subjects    *data.OAuthSubjectProvider
	apps        *data.OAuthAppProvider
	productApps *data.ProductOAuthAppProvider
}

// NewOAuthAppRepository 创建管理端第三方登录配置仓储。
func NewOAuthAppRepository(
	subjects *data.OAuthSubjectProvider,
	apps *data.OAuthAppProvider,
	productApps *data.ProductOAuthAppProvider,
) *OAuthAppRepository {
	return &OAuthAppRepository{
		subjects:    subjects,
		apps:        apps,
		productApps: productApps,
	}
}

// OAuthSubjectRecord 描述仓储层向业务层返回的纯开放平台主体只读记录（禁止暴露 *ent 实体）。
type OAuthSubjectRecord struct {
	ID       int
	Provider int
	Name     string
	Status   int
}

// OAuthAppRecord 描述仓储层向业务层返回的纯第三方应用只读记录（含保留旧密文所需的 Config，禁止暴露 *ent 实体）。
type OAuthAppRecord struct {
	ID        int
	Provider  int
	AppType   int
	SubjectID *int
	Name      string
	AppID     string
	Config    sharedmodel.OAuthAppConfig
	Status    int
}

// ListSubjects 按过滤条件查询开放平台主体列表并单次聚合统计各主体下的应用数量（杜绝 N+1 查询）。
func (r *OAuthAppRepository) ListSubjects(ctx context.Context, filter model.OAuthSubjectFilter) ([]model.OAuthSubjectItem, error) {
	rows, err := r.subjects.List(ctx, data.ListOAuthSubjectsFilter{
		Provider: filter.Provider,
		Status:   filter.Status,
		Keyword:  filter.Keyword,
	})
	if err != nil {
		return nil, err
	}
	subjectIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		subjectIDs = append(subjectIDs, row.ID)
	}
	countMap, err := r.apps.CountGroupBySubjectIDs(ctx, subjectIDs)
	if err != nil {
		return nil, err
	}
	items := make([]model.OAuthSubjectItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapOAuthSubject(row, countMap[row.ID]))
	}
	return items, nil
}

// GetSubject 按主键查询单个开放平台主体纯记录。
func (r *OAuthAppRepository) GetSubject(ctx context.Context, id int) (OAuthSubjectRecord, error) {
	row, err := r.subjects.GetByID(ctx, id)
	if err != nil {
		if data.IsNotFound(err) {
			return OAuthSubjectRecord{}, model.NewError(model.ErrorNotFound, "OAUTH_SUBJECT_NOT_FOUND", "开放平台主体不存在")
		}
		return OAuthSubjectRecord{}, err
	}
	return OAuthSubjectRecord{
		ID:       row.ID,
		Provider: row.Provider,
		Name:     row.Name,
		Status:   row.Status,
	}, nil
}

// CreateSubject 新增一条开放平台主体记录并转换唯一冲突错误。
func (r *OAuthAppRepository) CreateSubject(ctx context.Context, provider int, name string, status int, remark string) (model.OAuthSubjectItem, error) {
	row, err := r.subjects.Create(ctx, data.CreateOAuthSubjectInput{
		Provider: provider,
		Name:     name,
		Status:   status,
		Remark:   remark,
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorConflict, "OAUTH_SUBJECT_EXISTS", "同平台下已存在同名开放平台主体")
		}
		return model.OAuthSubjectItem{}, err
	}
	return mapOAuthSubject(row, 0), nil
}

// UpdateSubject 更新开放平台主体信息。
func (r *OAuthAppRepository) UpdateSubject(ctx context.Context, id int, input model.UpdateOAuthSubjectInput) (model.OAuthSubjectItem, error) {
	row, err := r.subjects.Update(ctx, id, data.UpdateOAuthSubjectInput{
		Name:   input.Name,
		Status: input.Status,
		Remark: input.Remark,
	})
	if err != nil {
		if data.IsNotFound(err) {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorNotFound, "OAUTH_SUBJECT_NOT_FOUND", "开放平台主体不存在")
		}
		if ent.IsConstraintError(err) {
			return model.OAuthSubjectItem{}, model.NewError(model.ErrorConflict, "OAUTH_SUBJECT_EXISTS", "同平台下已存在同名开放平台主体")
		}
		return model.OAuthSubjectItem{}, err
	}
	count, err := r.apps.CountBySubjectID(ctx, row.ID)
	if err != nil {
		return model.OAuthSubjectItem{}, err
	}
	return mapOAuthSubject(row, count), nil
}

// DeleteSubject 在确认无应用关联后删除指定开放平台主体。
func (r *OAuthAppRepository) DeleteSubject(ctx context.Context, id int) error {
	if _, err := r.GetSubject(ctx, id); err != nil {
		return err
	}
	count, err := r.apps.CountBySubjectID(ctx, id)
	if err != nil {
		return err
	}
	if count > 0 {
		return model.NewError(model.ErrorConflict, "OAUTH_SUBJECT_IN_USE", "该开放平台主体下仍有关联应用账号，请先解除关联或删除应用")
	}
	return r.subjects.Delete(ctx, id)
}

// ListApps 按条件查询第三方应用账号池并补齐主体名称与产品引用计数。
func (r *OAuthAppRepository) ListApps(ctx context.Context, filter model.OAuthAppFilter) ([]model.OAuthAppItem, error) {
	rows, err := r.apps.List(ctx, data.ListOAuthAppsFilter{
		Provider:  filter.Provider,
		AppType:   filter.AppType,
		SubjectID: filter.SubjectID,
		Status:    filter.Status,
		Keyword:   filter.Keyword,
	})
	if err != nil {
		return nil, err
	}
	return r.decorateApps(ctx, rows)
}

// ListEnabledOptions 查询全部启用中的主体与启用中的应用账号供产品选用。
func (r *OAuthAppRepository) ListEnabledOptions(ctx context.Context) (model.OAuthAppOptions, error) {
	enabledStatus := sharedmodel.OAuthStatusEnabled
	subjects, err := r.ListSubjects(ctx, model.OAuthSubjectFilter{Status: &enabledStatus})
	if err != nil {
		return model.OAuthAppOptions{}, err
	}
	appRows, err := r.apps.ListEnabled(ctx)
	if err != nil {
		return model.OAuthAppOptions{}, err
	}
	apps, err := r.decorateApps(ctx, appRows)
	if err != nil {
		return model.OAuthAppOptions{}, err
	}
	return model.OAuthAppOptions{Subjects: subjects, Apps: apps}, nil
}

// GetAppRecord 按主键获取第三方应用纯领域记录（不向 biz 暴露 *ent.OAuthApp 指针）。
func (r *OAuthAppRepository) GetAppRecord(ctx context.Context, id int) (OAuthAppRecord, error) {
	row, err := r.apps.GetByID(ctx, id)
	if err != nil {
		if data.IsNotFound(err) {
			return OAuthAppRecord{}, model.NewError(model.ErrorNotFound, "OAUTH_APP_NOT_FOUND", "第三方应用账号不存在")
		}
		return OAuthAppRecord{}, err
	}
	return toOAuthAppRecord(row), nil
}

// GetAppRecordsByIDs 批量获取指定主键集合对应的应用纯领域记录映射。
func (r *OAuthAppRepository) GetAppRecordsByIDs(ctx context.Context, ids []int) (map[int]OAuthAppRecord, error) {
	rows, err := r.apps.GetByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	result := make(map[int]OAuthAppRecord, len(rows))
	for id, row := range rows {
		result[id] = toOAuthAppRecord(row)
	}
	return result, nil
}

// ListProductIDsByOAuthAppID 反查所有引用了指定应用账号的产品 ID 列表，供全局应用编辑或停用后联动失效缓存。
func (r *OAuthAppRepository) ListProductIDsByOAuthAppID(ctx context.Context, oauthAppID int) ([]int, error) {
	return r.productApps.ListProductIDsByOAuthAppID(ctx, oauthAppID)
}

// toOAuthAppRecord 将主库 OAuthApp Ent 实体转换为仓储层纯领域记录。
func toOAuthAppRecord(row *ent.OAuthApp) OAuthAppRecord {
	return OAuthAppRecord{
		ID:        row.ID,
		Provider:  row.Provider,
		AppType:   row.AppType,
		SubjectID: row.SubjectID,
		Name:      row.Name,
		AppID:     row.AppID,
		Config:    row.Config,
		Status:    row.Status,
	}
}

// CreateOAuthAppRecord 描述仓储层新增第三方应用账号所需的落库参数。
type CreateOAuthAppRecord struct {
	Provider  int
	AppType   int
	SubjectID *int
	Name      string
	AppID     string
	Config    sharedmodel.OAuthAppConfig
	Status    int
	Remark    string
}

// UpdateOAuthAppRecord 描述仓储层更新第三方应用账号所需的落库参数。
type UpdateOAuthAppRecord struct {
	SubjectID    *int
	ClearSubject bool
	Name         *string
	AppID        *string
	Config       *sharedmodel.OAuthAppConfig
	Status       *int
	Remark       *string
}

// ProductOAuthBindingRecord 描述仓储层覆盖保存产品第三方应用映射所需的单条参数。
type ProductOAuthBindingRecord struct {
	Provider   int
	AppType    int
	OAuthAppID int
	IsDefault  bool
	Enabled    bool
}

// CreateApp 新增第三方应用账号并转换唯一约束冲突。
func (r *OAuthAppRepository) CreateApp(ctx context.Context, input CreateOAuthAppRecord) (model.OAuthAppItem, error) {
	row, err := r.apps.Create(ctx, data.CreateOAuthAppInput{
		Provider:  input.Provider,
		AppType:   input.AppType,
		SubjectID: input.SubjectID,
		Name:      input.Name,
		AppID:     input.AppID,
		Config:    input.Config,
		Status:    input.Status,
		Remark:    input.Remark,
	})
	if err != nil {
		if ent.IsConstraintError(err) {
			return model.OAuthAppItem{}, model.NewError(model.ErrorConflict, "OAUTH_APP_EXISTS", "应用名称或同平台下的 AppID 已存在")
		}
		return model.OAuthAppItem{}, err
	}
	items, err := r.decorateApps(ctx, []*ent.OAuthApp{row})
	if err != nil {
		return model.OAuthAppItem{}, err
	}
	return items[0], nil
}

// UpdateApp 更新第三方应用账号配置并转换唯一约束冲突。
func (r *OAuthAppRepository) UpdateApp(ctx context.Context, id int, input UpdateOAuthAppRecord) (model.OAuthAppItem, error) {
	row, err := r.apps.Update(ctx, id, data.UpdateOAuthAppInput{
		SubjectID:    input.SubjectID,
		ClearSubject: input.ClearSubject,
		Name:         input.Name,
		AppID:        input.AppID,
		Config:       input.Config,
		Status:       input.Status,
		Remark:       input.Remark,
	})
	if err != nil {
		if data.IsNotFound(err) {
			return model.OAuthAppItem{}, model.NewError(model.ErrorNotFound, "OAUTH_APP_NOT_FOUND", "第三方应用账号不存在")
		}
		if ent.IsConstraintError(err) {
			return model.OAuthAppItem{}, model.NewError(model.ErrorConflict, "OAUTH_APP_EXISTS", "应用名称或同平台下的 AppID 已存在")
		}
		return model.OAuthAppItem{}, err
	}
	items, err := r.decorateApps(ctx, []*ent.OAuthApp{row})
	if err != nil {
		return model.OAuthAppItem{}, err
	}
	return items[0], nil
}

// DeleteApp 在确认未被产品选用后删除指定第三方应用账号。
func (r *OAuthAppRepository) DeleteApp(ctx context.Context, id int) error {
	if _, err := r.GetAppRecord(ctx, id); err != nil {
		return err
	}
	usedCount, err := r.productApps.CountByOAuthAppID(ctx, id)
	if err != nil {
		return err
	}
	if usedCount > 0 {
		return model.NewError(model.ErrorConflict, "OAUTH_APP_IN_USE", "该第三方应用账号正在被产品使用，请先在产品设置中解除选用")
	}
	return r.apps.Delete(ctx, id)
}

// GetProductSetting 查询单个产品的第三方登录应用选用列表并关联展示应用名称与主体信息。
func (r *OAuthAppRepository) GetProductSetting(ctx context.Context, productID int) (model.ProductOAuthSetting, error) {
	rows, err := r.productApps.ListByProduct(ctx, productID)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}
	return r.decorateProductSetting(ctx, productID, rows)
}

// ReplaceProductSetting 在事务内覆盖保存产品的第三方登录应用选用配置。
func (r *OAuthAppRepository) ReplaceProductSetting(
	ctx context.Context,
	productID int,
	updatedBy int,
	items []ProductOAuthBindingRecord,
) (model.ProductOAuthSetting, error) {
	inputs := make([]data.ProductOAuthAppBindingInput, 0, len(items))
	for _, item := range items {
		inputs = append(inputs, data.ProductOAuthAppBindingInput{
			Provider:   item.Provider,
			AppType:    item.AppType,
			OAuthAppID: item.OAuthAppID,
			IsDefault:  item.IsDefault,
			Enabled:    item.Enabled,
		})
	}
	rows, err := r.productApps.ReplaceForProduct(ctx, productID, updatedBy, inputs)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}
	return r.decorateProductSetting(ctx, productID, rows)
}

// decorateApps 单次批量加载主体名称与产品引用计数（杜绝 N+1 查询），组装脱敏后的应用账号视图列表。
func (r *OAuthAppRepository) decorateApps(ctx context.Context, rows []*ent.OAuthApp) ([]model.OAuthAppItem, error) {
	subjectIDs := make([]int, 0, len(rows))
	appIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		appIDs = append(appIDs, row.ID)
		if row.SubjectID != nil && *row.SubjectID > 0 {
			subjectIDs = append(subjectIDs, *row.SubjectID)
		}
	}
	subjectMap, err := r.subjects.GetByIDs(ctx, subjectIDs)
	if err != nil {
		return nil, err
	}
	productCountMap, err := r.productApps.CountGroupByOAuthAppIDs(ctx, appIDs)
	if err != nil {
		return nil, err
	}
	items := make([]model.OAuthAppItem, 0, len(rows))
	for _, row := range rows {
		subjectName := ""
		if row.SubjectID != nil {
			if sub, ok := subjectMap[*row.SubjectID]; ok {
				subjectName = sub.Name
			}
		}
		items = append(items, mapOAuthApp(row, subjectName, productCountMap[row.ID]))
	}
	return items, nil
}

// decorateProductSetting 关联应用账号池与主体名称，构建产品级第三方登录配置视图。
func (r *OAuthAppRepository) decorateProductSetting(ctx context.Context, productID int, rows []*ent.ProductOAuthApp) (model.ProductOAuthSetting, error) {
	appIDs := make([]int, 0, len(rows))
	for _, row := range rows {
		appIDs = append(appIDs, row.OauthAppID)
	}
	appMap, err := r.apps.GetByIDs(ctx, appIDs)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}
	subjectIDs := make([]int, 0, len(appMap))
	for _, app := range appMap {
		if app.SubjectID != nil && *app.SubjectID > 0 {
			subjectIDs = append(subjectIDs, *app.SubjectID)
		}
	}
	subjectMap, err := r.subjects.GetByIDs(ctx, subjectIDs)
	if err != nil {
		return model.ProductOAuthSetting{}, err
	}
	items := make([]model.ProductOAuthAppItem, 0, len(rows))
	for _, row := range rows {
		app := appMap[row.OauthAppID]
		appName, appIDStr, subjectName := "", "", ""
		var subjectID *int
		if app != nil {
			appName = app.Name
			appIDStr = app.AppID
			subjectID = app.SubjectID
			if app.SubjectID != nil {
				if sub, ok := subjectMap[*app.SubjectID]; ok {
					subjectName = sub.Name
				}
			}
		}
		items = append(items, model.ProductOAuthAppItem{
			ID:            row.ID,
			ProductID:     row.ProductID,
			Provider:      row.Provider,
			ProviderCode:  sharedmodel.OAuthProviderCode(row.Provider),
			ProviderLabel: sharedmodel.OAuthProviderLabel(row.Provider),
			AppType:       row.AppType,
			AppTypeCode:   sharedmodel.OAuthAppTypeCode(row.AppType),
			AppTypeLabel:  sharedmodel.OAuthAppTypeLabel(row.AppType),
			OAuthAppID:    row.OauthAppID,
			IsDefault:     row.IsDefault,
			Enabled:       row.Enabled,
			SubjectID:     subjectID,
			SubjectName:   subjectName,
			AppName:       appName,
			AppID:         appIDStr,
		})
	}
	return model.ProductOAuthSetting{ProductID: productID, Items: items}, nil
}

// mapOAuthSubject 将主库主体实体转换为管理端响应 DTO。
func mapOAuthSubject(row *ent.OAuthSubject, appCount int) model.OAuthSubjectItem {
	return model.OAuthSubjectItem{
		ID:            row.ID,
		Provider:      row.Provider,
		ProviderCode:  sharedmodel.OAuthProviderCode(row.Provider),
		ProviderLabel: sharedmodel.OAuthProviderLabel(row.Provider),
		Name:          row.Name,
		Status:        row.Status,
		Remark:        row.Remark,
		AppCount:      appCount,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
	}
}

// mapOAuthApp 将主库应用实体转换为脱敏后的管理端响应 DTO（严禁回显 SecretCipher）。
func mapOAuthApp(row *ent.OAuthApp, subjectName string, productCount int) model.OAuthAppItem {
	return model.OAuthAppItem{
		ID:            row.ID,
		Provider:      row.Provider,
		ProviderCode:  sharedmodel.OAuthProviderCode(row.Provider),
		ProviderLabel: sharedmodel.OAuthProviderLabel(row.Provider),
		AppType:       row.AppType,
		AppTypeCode:   sharedmodel.OAuthAppTypeCode(row.AppType),
		AppTypeLabel:  sharedmodel.OAuthAppTypeLabel(row.AppType),
		SubjectID:     row.SubjectID,
		SubjectName:   subjectName,
		Name:          row.Name,
		AppID:         row.AppID,
		Config: model.OAuthAppConfigView{
			SecretMasked:   row.Config.SecretMasked,
			RedirectURI:    row.Config.RedirectURI,
			Scopes:         row.Config.Scopes,
			MPAuthScope:    row.Config.MPAuthScope,
			UnionIDEnabled: row.Config.UnionIDEnabled,
		},
		Status:       row.Status,
		Remark:       row.Remark,
		ProductCount: productCount,
		CreatedAt:    row.CreatedAt,
		UpdatedAt:    row.UpdatedAt,
	}
}
