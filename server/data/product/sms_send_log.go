package product

import (
	"context"
	stdsql "database/sql"
	"fmt"
	"strings"
	"time"

	"project.com/data/product/ent"
	"project.com/data/product/ent/smssendlog"
	sharedmodel "project.com/model"
)

// SMSSendLogCreateInput 描述向产品子库 sms_send_logs 分区表写入单次短信投递记录的入参。
type SMSSendLogCreateInput struct {
	MessageID         string
	CorrelationID     string
	Phone             string
	Scene             string
	Provider          string
	SignName          string
	TemplateID        string
	Status            int
	RetryCount        int
	DurationMS        int64
	ProviderRequestID string
	ProviderSerialNo  string
	ErrorCode         string
	ErrorMessage      string
	CreatedAt         time.Time
}

// SMSSendLogFilter 描述管理端分页查询 sms_send_logs 的多维筛选条件。
type SMSSendLogFilter struct {
	Phone     string
	Scene     string
	Status    *int
	Provider  string
	MessageID string
	StartAt   *time.Time
	EndAt     *time.Time
	Page      int
	PageSize  int
}

// SMSSendLogProvider 封装产品子库 sms_send_logs 按月分区表的写入、多维分页查询与分批清理能力。
type SMSSendLogProvider struct {
	client *ent.Client
	sqlDB  *stdsql.DB
}

// Create 在当前产品子库写入一条脱敏短信投递记录，并返回纯值结构体（不向调用方泄漏 Ent 指针）。
func (p *SMSSendLogProvider) Create(ctx context.Context, input SMSSendLogCreateInput) (sharedmodel.SMSSendLogRecord, error) {
	createdAt := input.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	row, err := p.client.SmsSendLog.Create().
		SetMessageID(strings.TrimSpace(input.MessageID)).
		SetCorrelationID(strings.TrimSpace(input.CorrelationID)).
		SetPhone(strings.TrimSpace(input.Phone)).
		SetScene(strings.ToLower(strings.TrimSpace(input.Scene))).
		SetProvider(strings.ToLower(strings.TrimSpace(input.Provider))).
		SetSignName(strings.TrimSpace(input.SignName)).
		SetTemplateID(strings.TrimSpace(input.TemplateID)).
		SetStatus(input.Status).
		SetRetryCount(input.RetryCount).
		SetDurationMs(input.DurationMS).
		SetProviderRequestID(strings.TrimSpace(input.ProviderRequestID)).
		SetProviderSerialNo(strings.TrimSpace(input.ProviderSerialNo)).
		SetErrorCode(strings.TrimSpace(input.ErrorCode)).
		SetErrorMessage(strings.TrimSpace(input.ErrorMessage)).
		SetCreatedAt(createdAt).
		Save(ctx)
	if err != nil {
		return sharedmodel.SMSSendLogRecord{}, err
	}
	return toSMSSendLogRecord(row), nil
}

// List 按手机号、场景、状态、通道、消息 ID 与时间区间分页查询短信投递记录（按 created_at DESC, id DESC 排序）。
func (p *SMSSendLogProvider) List(ctx context.Context, filter SMSSendLogFilter) ([]sharedmodel.SMSSendLogRecord, int, error) {
	query := p.client.SmsSendLog.Query()
	if phone := strings.TrimSpace(filter.Phone); phone != "" {
		query = query.Where(smssendlog.PhoneEQ(phone))
	}
	if scene := strings.ToLower(strings.TrimSpace(filter.Scene)); scene != "" {
		query = query.Where(smssendlog.SceneEQ(scene))
	}
	if filter.Status != nil {
		query = query.Where(smssendlog.StatusEQ(*filter.Status))
	}
	if provider := strings.ToLower(strings.TrimSpace(filter.Provider)); provider != "" {
		query = query.Where(smssendlog.ProviderEQ(provider))
	}
	if messageID := strings.TrimSpace(filter.MessageID); messageID != "" {
		query = query.Where(smssendlog.MessageIDEQ(messageID))
	}
	if filter.StartAt != nil {
		query = query.Where(smssendlog.CreatedAtGTE(*filter.StartAt))
	}
	if filter.EndAt != nil {
		query = query.Where(smssendlog.CreatedAtLTE(*filter.EndAt))
	}

	total, err := query.Clone().Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []sharedmodel.SMSSendLogRecord{}, 0, nil
	}

	page := filter.Page
	if page <= 0 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	rows, err := query.
		Order(ent.Desc(smssendlog.FieldCreatedAt), ent.Desc(smssendlog.FieldID)).
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		All(ctx)
	if err != nil {
		return nil, 0, err
	}
	items := make([]sharedmodel.SMSSendLogRecord, 0, len(rows))
	for _, row := range rows {
		items = append(items, toSMSSendLogRecord(row))
	}
	return items, total, nil
}

// PurgeBeforeBatch 配合 created_at BRIN 索引与复合主键分批删除早于截止时间的 sms_send_logs 残留记录（含 DEFAULT 分区）。
func (p *SMSSendLogProvider) PurgeBeforeBatch(ctx context.Context, before time.Time, batchSize int) (int64, error) {
	if p.sqlDB == nil {
		return 0, fmt.Errorf("product sql db is unavailable")
	}
	if batchSize <= 0 {
		batchSize = 1000
	}
	res, err := p.sqlDB.ExecContext(
		ctx,
		`DELETE FROM sms_send_logs
		 WHERE (id, created_at) IN (
			SELECT id, created_at FROM sms_send_logs
			WHERE created_at < $1
			LIMIT $2
		 )`,
		before,
		batchSize,
	)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// toSMSSendLogRecord 将 Ent 短信发送日志实体映射为跨层共享纯值结构体。
func toSMSSendLogRecord(row *ent.SmsSendLog) sharedmodel.SMSSendLogRecord {
	if row == nil {
		return sharedmodel.SMSSendLogRecord{}
	}
	return sharedmodel.SMSSendLogRecord{
		ID:                row.ID,
		MessageID:         row.MessageID,
		CorrelationID:     row.CorrelationID,
		Phone:             row.Phone,
		Scene:             row.Scene,
		Provider:          row.Provider,
		SignName:          row.SignName,
		TemplateID:        row.TemplateID,
		Status:            row.Status,
		RetryCount:        row.RetryCount,
		DurationMS:        row.DurationMs,
		ProviderRequestID: row.ProviderRequestID,
		ProviderSerialNo:  row.ProviderSerialNo,
		ErrorCode:         row.ErrorCode,
		ErrorMessage:      row.ErrorMessage,
		CreatedAt:         row.CreatedAt,
	}
}
