package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/dialect/entsql"
	"entgo.io/ent/schema"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
)

// UserPoint 定义单个产品子库中的会员积分批次表（永久积分每用户唯一 1 条，活动积分每用户唯一 1 条，普通临时积分多条）。
type UserPoint struct{ ent.Schema }

// Annotations 显式绑定物理表名 user_points。
func (UserPoint) Annotations() []schema.Annotation {
	return []schema.Annotation{entsql.Annotation{Table: "user_points"}}
}

// Fields 定义 user_points 表字段，所有积分数量采用 BIGINT centi（100 = 1 积分，1 = 0.01 积分）。
func (UserPoint) Fields() []ent.Field {
	return []ent.Field{
		field.Int("user_id").Positive(),
		field.Int("point_type").SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.Int("biz_type").SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.Int64("total_centi").Default(0),
		field.Int64("balance_centi").Default(0),
		field.Int64("frozen_centi").Default(0),
		field.Time("expire_at").Optional().Nillable(),
		field.Int("status").Default(1).SchemaType(map[string]string{dialect.Postgres: "smallint"}),
		field.String("source_ref").Default("").MaxLen(128),
		field.String("remark").Default("").MaxLen(255),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义用户维度与批次状态检索索引（永久/活动部分唯一索引与 FEFO 部分索引在 Atlas 迁移 SQL 中维护）。
func (UserPoint) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("user_id", "point_type", "status"),
		index.Fields("user_id", "source_ref"),
		index.Fields("point_type", "status", "expire_at"),
	}
}
