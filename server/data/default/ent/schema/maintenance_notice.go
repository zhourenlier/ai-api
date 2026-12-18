package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/dialect"
	"entgo.io/ent/schema/field"
	"entgo.io/ent/schema/index"
	sharedmodel "project.com/model"
)

// MaintenanceNotice 定义主库中的单产品维护通知模型。
type MaintenanceNotice struct{ ent.Schema }

// Fields 定义 maintenance_notices 表字段；通过整数 product_id 逻辑关联产品。
func (MaintenanceNotice) Fields() []ent.Field {
	return []ent.Field{
		field.Int("product_id").Positive().Immutable(),
		field.String("title").NotEmpty(),
		field.Text("content").NotEmpty(),
		field.Int("status").Default(sharedmodel.MaintenanceStatusDisabled).SchemaType(map[string]string{
			dialect.Postgres: "smallint",
		}),
		field.Time("start_at").Optional().Nillable(),
		field.Time("end_at").Optional().Nillable(),
		field.Int("updated_by").Optional().Nillable(),
		field.Time("created_at").Default(time.Now).Immutable(),
		field.Time("updated_at").Default(time.Now).UpdateDefault(time.Now),
	}
}

// Indexes 定义按产品与开关状态查询的复合索引。
func (MaintenanceNotice) Indexes() []ent.Index {
	return []ent.Index{
		index.Fields("product_id", "status"),
		index.Fields("status"),
	}
}
