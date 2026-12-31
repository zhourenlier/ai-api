package product

import (
	"context"
	stdsql "database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"time"

	"project.com/data/product/point"
)

const (
	// DefaultPartitionAheadMonths 表示默认提前预建未来月度分区的月数（当月 + 未来 3 个月）。
	DefaultPartitionAheadMonths = 3
	// DefaultPartitionAheadYears 表示默认提前预建未来独立年度积分记录物理分表的年数（当年 + 明年）。
	DefaultPartitionAheadYears = point.DefaultLogTableAheadYears
	// TableSourceEventLogs 为产品子库设备事件明细分区父表名。
	TableSourceEventLogs = "source_event_logs"
	// TableUserOperationLogs 为产品子库用户操作日志分区父表名。
	TableUserOperationLogs = "user_operation_logs"
	// TableSMSSendLogs 为产品子库短信发送流水按月分区父表名。
	TableSMSSendLogs = "sms_send_logs"
	// TableUserPointLogs 为产品子库会员积分变动记录按年独立物理分表统一前缀。
	TableUserPointLogs = point.PointLogTablePrefix
)

// ManagedMonthlyPartitionTables 列出所有由产品子库自动维护按月范围分区的日志表白名单。
var ManagedMonthlyPartitionTables = []string{
	TableSourceEventLogs,
	TableUserOperationLogs,
	TableSMSSendLogs,
}

var (
	allowedPartitionTables = map[string]struct{}{
		TableSourceEventLogs:   {},
		TableUserOperationLogs: {},
		TableSMSSendLogs:       {},
	}
	monthlyPartitionNamePattern = regexp.MustCompile(`^([a-z_]+)_(\d{4})_(\d{2})$`)
)

// PartitionMonthWindow 描述单个月度子分区的表名与左闭右开时间范围。
type PartitionMonthWindow struct {
	ParentTable   string
	PartitionName string
	StartAt       time.Time
	EndAt         time.Time
}

// BuildMonthlyPartitionWindows 根据参考时间、业务时区与提前预建月数，生成当月及未来数月的分区窗口列表。
func BuildMonthlyPartitionWindows(parentTable string, loc *time.Location, now time.Time, aheadMonths int) ([]PartitionMonthWindow, error) {
	if err := validatePartitionParentTable(parentTable); err != nil {
		return nil, err
	}
	loc = normalizePartitionLocation(loc)
	if aheadMonths < 0 {
		aheadMonths = DefaultPartitionAheadMonths
	}
	base := now.In(loc)
	monthStart := time.Date(base.Year(), base.Month(), 1, 0, 0, 0, 0, loc)
	windows := make([]PartitionMonthWindow, 0, aheadMonths+1)
	for offset := 0; offset <= aheadMonths; offset++ {
		start := monthStart.AddDate(0, offset, 0)
		end := start.AddDate(0, 1, 0)
		windows = append(windows, PartitionMonthWindow{
			ParentTable:   parentTable,
			PartitionName: fmt.Sprintf("%s_%04d_%02d", parentTable, start.Year(), int(start.Month())),
			StartAt:       start,
			EndAt:         end,
		})
	}
	return windows, nil
}

// ParseMonthlyPartitionEnd 解析按月命名子分区的结束边界时间（次月 1 日 00:00:00）；不匹配父表命名规范时返回 false。
func ParseMonthlyPartitionEnd(parentTable, partitionName string, loc *time.Location) (time.Time, bool) {
	matches := monthlyPartitionNamePattern.FindStringSubmatch(partitionName)
	if len(matches) != 4 || matches[1] != parentTable {
		return time.Time{}, false
	}
	year, err := strconv.Atoi(matches[2])
	if err != nil {
		return time.Time{}, false
	}
	month, err := strconv.Atoi(matches[3])
	if err != nil || month < 1 || month > 12 {
		return time.Time{}, false
	}
	loc = normalizePartitionLocation(loc)
	return time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc).AddDate(0, 1, 0), true
}

// EnsureLogPartitions 幂等为产品子库全部托管月度分区表创建未来子分区，并预建当年与明年独立积分记录物理分表，返回本次新建总数。
func EnsureLogPartitions(ctx context.Context, db *stdsql.DB, loc *time.Location, now time.Time, aheadMonths int) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("product sql db is unavailable")
	}
	var created int64
	for _, parentTable := range ManagedMonthlyPartitionTables {
		count, err := EnsureTableMonthlyPartitions(ctx, db, parentTable, loc, now, aheadMonths)
		if err != nil {
			return created, err
		}
		created += count
	}
	yearlyCount, err := EnsureYearlyPointLogTables(ctx, db, loc, now, DefaultPartitionAheadYears)
	if err != nil {
		return created + yearlyCount, err
	}
	return created + yearlyCount, nil
}

// BuildYearlyPartitionWindows 根据参考时间、业务时区与提前预建年数，生成当年及未来数年的按年独立积分记录物理分表窗口列表。
func BuildYearlyPartitionWindows(tablePrefix string, loc *time.Location, now time.Time, aheadYears int) ([]PartitionMonthWindow, error) {
	if tablePrefix != TableUserPointLogs {
		return nil, fmt.Errorf("unsupported yearly sharded table prefix: %q", tablePrefix)
	}
	rawWindows := point.BuildYearlyLogTableWindows(loc, now, aheadYears)
	windows := make([]PartitionMonthWindow, 0, len(rawWindows))
	for _, w := range rawWindows {
		windows = append(windows, PartitionMonthWindow{
			ParentTable:   tablePrefix,
			PartitionName: w.TableName,
			StartAt:       w.StartAt,
			EndAt:         w.EndAt,
		})
	}
	return windows, nil
}

// EnsureYearlyPointLogTables 幂等为产品子库创建当年与未来 aheadYears 年的按年独立物理分表（如 user_point_logs_2026、user_point_logs_2027），返回本次新建表数。
func EnsureYearlyPointLogTables(ctx context.Context, db *stdsql.DB, loc *time.Location, now time.Time, aheadYears int) (int64, error) {
	return point.EnsureYearlyPointLogTables(ctx, db, normalizePartitionLocation(loc), now, aheadYears)
}

// EnsureTableMonthlyPartitions 幂等为单张托管日志分区父表确保 DEFAULT 兜底分区及当月与未来数月子分区存在。
func EnsureTableMonthlyPartitions(ctx context.Context, db *stdsql.DB, parentTable string, loc *time.Location, now time.Time, aheadMonths int) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("product sql db is unavailable")
	}
	windows, err := BuildMonthlyPartitionWindows(parentTable, loc, now, aheadMonths)
	if err != nil {
		return 0, err
	}
	partitioned, err := isPartitionedTable(ctx, db, parentTable)
	if err != nil {
		return 0, err
	}
	if !partitioned {
		slog.Warn("skip monthly partition ensure on non-partitioned legacy table", "table", parentTable)
		return 0, nil
	}
	existing, err := listChildPartitions(ctx, db, parentTable)
	if err != nil {
		return 0, err
	}
	var created int64
	defaultName := parentTable + "_default"
	if _, ok := existing[defaultName]; !ok {
		ddl := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS "%s" PARTITION OF "%s" DEFAULT`, defaultName, parentTable)
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return created, fmt.Errorf("create default partition %s: %w", defaultName, err)
		}
		created++
	}
	for _, win := range windows {
		if _, ok := existing[win.PartitionName]; ok {
			continue
		}
		ddl := fmt.Sprintf(
			`CREATE TABLE IF NOT EXISTS "%s" PARTITION OF "%s" FOR VALUES FROM ('%s') TO ('%s')`,
			win.PartitionName,
			win.ParentTable,
			win.StartAt.UTC().Format(time.RFC3339),
			win.EndAt.UTC().Format(time.RFC3339),
		)
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return created, fmt.Errorf("create monthly partition %s: %w", win.PartitionName, err)
		}
		created++
	}
	return created, nil
}

// DropExpiredMonthlyPartitions 安全卸载并删除结束时间不晚于 cutoffTime 的整月历史分区，返回已删除的分区表名列表。
func DropExpiredMonthlyPartitions(ctx context.Context, db *stdsql.DB, parentTable string, loc *time.Location, cutoffTime time.Time) ([]string, error) {
	if db == nil {
		return nil, fmt.Errorf("product sql db is unavailable")
	}
	if err := validatePartitionParentTable(parentTable); err != nil {
		return nil, err
	}
	partitioned, err := isPartitionedTable(ctx, db, parentTable)
	if err != nil {
		return nil, err
	}
	if !partitioned {
		slog.Warn("skip expired partition drop on non-partitioned legacy table", "table", parentTable)
		return nil, nil
	}
	loc = normalizePartitionLocation(loc)
	cutoff := cutoffTime.In(loc)

	existing, err := listChildPartitions(ctx, db, parentTable)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for partName := range existing {
		partEnd, ok := ParseMonthlyPartitionEnd(parentTable, partName, loc)
		if !ok || partEnd.After(cutoff) {
			continue
		}
		if err := detachPartitionWithTimeout(ctx, db, parentTable, partName); err != nil {
			return dropped, fmt.Errorf("detach expired partition %s: %w", partName, err)
		}
		dropSQL := fmt.Sprintf(`DROP TABLE IF EXISTS "%s"`, partName)
		if _, err := db.ExecContext(ctx, dropSQL); err != nil {
			return dropped, fmt.Errorf("drop expired partition %s: %w", partName, err)
		}
		dropped = append(dropped, partName)
	}
	return dropped, nil
}

// detachPartitionWithTimeout 在短事务与 3 秒锁超时保护下安全卸载过期分区（兼容存在 DEFAULT 兜底分区的 PostgreSQL 父表）。
func detachPartitionWithTimeout(ctx context.Context, db *stdsql.DB, parentTable, partName string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `SET LOCAL lock_timeout = '3s'`); err != nil {
		return err
	}
	detachSQL := fmt.Sprintf(`ALTER TABLE "%s" DETACH PARTITION "%s"`, parentTable, partName)
	if _, err := tx.ExecContext(ctx, detachSQL); err != nil {
		return err
	}
	return tx.Commit()
}

// isPartitionedTable 检查当前 Schema 下指定表是否为 PostgreSQL 原生分区父表（relkind = 'p'），避免历史非分区表触发 42P17 报错。
func isPartitionedTable(ctx context.Context, db *stdsql.DB, parentTable string) (bool, error) {
	var relkind string
	err := db.QueryRowContext(
		ctx,
		`SELECT c.relkind::text
		 FROM pg_class c
		 JOIN pg_namespace ns ON c.relnamespace = ns.oid
		 WHERE ns.nspname = current_schema()
		   AND c.relname = $1`,
		parentTable,
	).Scan(&relkind)
	if err != nil {
		if errors.Is(err, stdsql.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("inspect table relkind for %s: %w", parentTable, err)
	}
	return relkind == "p", nil
}

// listChildPartitions 查询当前 Schema 下挂接在指定父表上的全部子分区表名集合。
func listChildPartitions(ctx context.Context, db *stdsql.DB, parentTable string) (map[string]struct{}, error) {
	rows, err := db.QueryContext(
		ctx,
		`SELECT child.relname
		 FROM pg_inherits
		 JOIN pg_class parent ON pg_inherits.inhparent = parent.oid
		 JOIN pg_class child ON pg_inherits.inhrelid = child.oid
		 JOIN pg_namespace ns ON parent.relnamespace = ns.oid
		 WHERE ns.nspname = current_schema()
		   AND parent.relname = $1`,
		parentTable,
	)
	if err != nil {
		return nil, fmt.Errorf("list child partitions for %s: %w", parentTable, err)
	}
	defer func() { _ = rows.Close() }()

	result := make(map[string]struct{})
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			return nil, fmt.Errorf("scan child partition for %s: %w", parentTable, scanErr)
		}
		result[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate child partitions for %s: %w", parentTable, err)
	}
	return result, nil
}

// validatePartitionParentTable 校验父表名处于托管白名单内，杜绝动态 DDL 注入风险。
func validatePartitionParentTable(parentTable string) error {
	if _, ok := allowedPartitionTables[parentTable]; !ok {
		return fmt.Errorf("unsupported partitioned table: %q", parentTable)
	}
	return nil
}

// ResolvePartitionLocation 按配置时区名解析分区与年度查询共用时区，缺省回退至 Asia/Shanghai。
func ResolvePartitionLocation(tz string) *time.Location {
	if tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil && loc != nil {
			return loc
		}
	}
	return normalizePartitionLocation(nil)
}

// normalizePartitionLocation 返回分区计算使用的时区对象，缺省回退至 Asia/Shanghai（严禁依赖系统默认本地时区）。
func normalizePartitionLocation(loc *time.Location) *time.Location {
	if loc != nil {
		return loc
	}
	if shanghai, err := time.LoadLocation("Asia/Shanghai"); err == nil && shanghai != nil {
		return shanghai
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}
