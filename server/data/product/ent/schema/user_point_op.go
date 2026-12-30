package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// UserPointOp 定义积分跨年全局幂等操作凭证表，记录在途预占状态与精确到 0.01 积分的拆桶快照（allocations）。
type UserPointOp struct{ ent.Schema }

// Annotations 显式绑定物理表名 user_point_ops。
func (UserPointOp) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "user_point_ops"}}
}

// Fields 定义 user_point_ops 表字段，所有积分数量采用 BIGINT centi 整数单位。
func (UserPointOp) Fields() []ent.Field {
	return []ent.Field{
		field.String("op_no").NotEmpty().MaxLen(40).Unique(),
		field.Int("user_id").Positive(),
		field.Int("op_type").SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.Int("biz_type").Default(0).SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.String("idempotency_key").NotEmpty().MaxLen(128).Unique(),
		field.String("ref_idempotency_key").Default("").MaxLen(128),
		field.Int64("points_centi").NonNegative(),
		field.Int64("actual_centi").Default(0),
		field.Int64("refunded_centi").Default(0),
		field.Int64("swap_perm_pending_centi").Default(0),
		field.Int("status").Default(1).SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.JSON("allocations", []sharedmodel.PointAllocation{}).Optional(),
		field.Int("point_type").Default(0).SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.Int("expire_days").Default(0),
		field.String("scene").Default("").MaxLen(64),
		field.String("remark").Default("").MaxLen(255),
		field.Int("operator_type").Default(1).SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.Int("operator_id").Default(0),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("completed_at").Optional().Nillable(),
	}
}

// Indexes 定义在途扣费统计索引、滞留巡检索引与原扣费单回溯索引（idempotency_key 为全表唯一约束）。
func (UserPointOp) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "op_type", "status"),
		index.Fields("status", "created_at"),
		index.Fields("status", "completed_at"),
		index.Fields("ref_idempotency_key"),
	}
}
