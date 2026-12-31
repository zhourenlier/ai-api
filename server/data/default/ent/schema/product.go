package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// Product 定义主库中的产品元数据与分库建库状态模型。
type Product struct{ ent.Schema }

// Fields 定义 products 表的核心字段与约束（不存储任何数据库地址或密码）。
func (Product) Fields() []ent.Field {
	return []ent.Field{
		field.String("product_key").NotEmpty().Unique().Immutable(),
		field.String("name").NotEmpty(),
		field.String("description").Default(""),
		field.String("db_name").NotEmpty().Unique().Immutable(),
		field.String("queue_mode").Default(sharedmodel.ProductQueueModeShared),
		field.Int("status").Default(sharedmodel.ProductStatusPending).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.String("schema_version").Default(""),
		field.Int("provision_attempts").Default(0),
		field.String("last_error").Default(""),
		field.Time("last_requested_at").Optional().Nillable(),
		field.Time("last_migrated_at").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按状态与队列模式查询的索引。
func (Product) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("status"),
		index.Fields("queue_mode"),
	}
}

// Edges 定义产品与管理员组的多对多反向数据范围关联。
func (Product) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("admin_groups", AdminGroup.Type).Ref("products"),
	}
}
